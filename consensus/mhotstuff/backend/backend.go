package backend

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	hotcommon "github.com/ethereum/go-ethereum/consensus/mhotstuff/common"
	hotcrypto "github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/db"
	hottypes "github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/event"
	"github.com/ethereum/go-ethereum/internal/ethapi"
	"github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/node"
	"github.com/ethereum/go-ethereum/trie"
	lru "github.com/hashicorp/golang-lru"
)

// размер кэша сообщений
const inmemoryMessages = 1024

// HotStuffBackend реализует Backend.
type HotStuffBackend struct {
	// логгер
	Logger log.Logger

	// секретный ключ валидатора
	SecretKey *hotcrypto.SecretKey
	// индекс валидатора в списке валидаторов
	Self uint64
	// список валидаторов
	Validators *hottypes.ValidatorList

	// шина событий для сообщений консенсуса
	HotStuffEventMux *event.TypeMux
	// распространитель сообщений
	broadcaster consensus.Broadcaster

	BlockChain  *core.BlockChain
	TxPool      *core.TxPool
	GenesisHash common.Hash

	// минимальный таймаут
	MinTimeout time.Duration
	// максимальный таймаут
	MaxTimeout time.Duration
	// прибавка на валидатора
	DeltaTimeout time.Duration

	// кэш известных сообщений
	knownMessages *lru.ARCCache
	// кэш отправленных сообщений
	sentMessages *lru.ARCCache
	// цепочка QC
	QCStorage *db.QCStorage
	GasLimit  uint64
}

// NewHotStuffBackend инициализирует
func NewHotStuffBackend(stack *node.Node, ethapi ethapi.Backend) (*HotStuffBackend, error) {
	logger := log.New("module", "backend")
	logger.Info("Initializing hotstuff backend")

	backend := ethapi.Engine().(*HotStuffBackend)

	// извлекаем blockchain, txpool
	blockchain, txpool, err := GetEthComponents(ethapi)
	if err != nil {
		return nil, err
	}
	backend.BlockChain = blockchain.(*core.BlockChain)
	backend.TxPool = txpool.(*core.TxPool)

	backend.knownMessages, _ = lru.NewARC(inmemoryMessages)
	backend.sentMessages, _ = lru.NewARC(inmemoryMessages)
	backend.HotStuffEventMux = new(event.TypeMux)

	// чтение генезис блока
	genesisBlock, err := ethapi.BlockByNumber(nil, 0)
	if err != nil {
		logger.Crit("Failed to get genesis block", "err", err)
		return nil, err
	}

	// получение конфигурации цепочки
	config := ethapi.ChainConfig().MHotStuff
	if config == nil {
		logger.Error("Failed to get config for hotstuff backend")
		return nil, fmt.Errorf("failed to get mhotstuff chain config")
	}
	backend.GasLimit = genesisBlock.GasLimit()
	backend.MinTimeout = time.Duration(config.MinTimeout) * time.Millisecond
	backend.MaxTimeout = time.Duration(config.MaxTimeout) * time.Millisecond
	backend.DeltaTimeout = time.Duration(config.DeltaTimeout) * time.Millisecond

	// получение списка валидаторов
	backend.Validators = hottypes.NewValidatorSet()
	for i, rawval := range config.Validators {
		// извлечение публичного ключа
		pk, err := hotcrypto.DerivePublicKeyFromString(rawval.BLSPubKey)
		if err != nil {
			log.Crit("Failed to derive public key from validator", "err", err)
			return nil, err
		}
		val := hottypes.Validator{PublicKey: pk}
		backend.Validators.IndexToVal[uint64(i)] = val
	}

	// вывод списка валидаторов (DEBUG):
	fmt.Println("Извлеченный список валидаторов: ")
	for index, val := range backend.Validators.IndexToVal {
		address := backend.Validators.ValToAddress[val]
		_pk, _ := val.Compress()
		pk := hex.EncodeToString(_pk)
		fmt.Printf("%d: %s | %s\n", index, "0x"+pk, address.String())
	}

	// извлечение BLS приватного ключа
	datadir := filepath.Join(stack.Config().DataDir, "geth", "blskeystore")
	keyStore := hotcrypto.NewBLSKeyStore(datadir, hotcrypto.StandardScryptN, hotcrypto.StandardScryptP)
	// пароль из переменной окружения
	password := os.Getenv("BLS_PASSWORD")
	_sk, _pk, err := keyStore.LoadKey(password)
	if err != nil {
		logger.Crit("Failed to load key", "err", err)
		return nil, err
	}
	// записываем секретный ключ
	backend.SecretKey = new(hotcrypto.SecretKey)
	backend.SecretKey.Sk = _sk

	// находим собственный индекс в списке валидаторов
	isFound := false
	for key, value := range backend.Validators.IndexToVal {
		compressedValue, _ := value.PublicKey.Compress()
		if bytes.Equal(compressedValue, _pk.Compress()) {
			backend.Self = key
			isFound = true
			break
		}
	}
	// если нашего публичного ключа нет в списке валидаторов
	if !isFound {
		logger.Crit("Failed to find self", "err", err)
		return nil, err
	}
	fmt.Println("I am", backend.Self)

	// проверяем что можно подписать и верифицировать сообщение:
	bls := hotcrypto.BLS{}
	msg := &hottypes.Message{
		Dom: hotcrypto.DomainPropose,
	}
	sig, _ := bls.Sign(msg, backend.SecretKey)
	ok, err := bls.Verify(msg, sig, &backend.Validators.GetByIndex(uint64(backend.Self)).PublicKey)
	if err != nil || !ok {
		logger.Debug("Failed to verify signature", "err", err)
	} else {
		logger.Debug("Sk and Pk is valid!")
	}

	backend.GenesisHash = genesisBlock.Hash()

	// открытие QCStorage
	backend.QCStorage, err = db.NewQCStorage(stack.Config().DataDir, backend.GenesisHash, backend.F())
	if err != nil {
		logger.Crit("Failed to create QC storage", "err", err)
		return nil, err
	}
	backend.QCStorage.TwoFPlusOne = backend.F()

	logger.Debug("Network F: ", backend.F())

	// создаем логгер
	backend.Logger = log.New("module", "hotstuff", "index", backend.Self)
	backend.Logger.Info("Initialized hotstuff backend successfully")

	return backend, nil
}

func (hp *HotStuffBackend) HandOverPeers(stack *node.Node) {
	addrs, _ := getAddressesFromStaticNodes(stack.Config().DataDir)
	fmt.Println(addrs)
	for i, val := range hp.Validators.IndexToVal {
		hp.Validators.ValToAddress[val] = addrs[i]
	}
}

// GetEthComponents извлекает blockchain и txPool из ethapi.Backend
func GetEthComponents(backend ethapi.Backend) (blockchain interface{}, txPool interface{}, err error) {
	// получаем значение backend
	backendVal := reflect.ValueOf(backend)

	// разыменовываем указатель
	if backendVal.Kind() == reflect.Ptr {
		if backendVal.IsNil() {
			return nil, nil, fmt.Errorf("backend is nil")
		}
		backendVal = backendVal.Elem()
	}

	// проверяем, что это структура
	if backendVal.Kind() != reflect.Struct {
		return nil, nil, fmt.Errorf("expected struct, got %v", backendVal.Kind())
	}

	// ищем поле "eth" в EthAPIBackend
	ethField := backendVal.FieldByName("Eth")
	if !ethField.IsValid() {
		return nil, nil, fmt.Errorf("field 'eth' not found in EthAPIBackend")
	}

	// разыменовываем указатель на Ethereum
	if ethField.Kind() == reflect.Ptr {
		if ethField.IsNil() {
			return nil, nil, fmt.Errorf("eth field is nil")
		}
		ethField = ethField.Elem()
	}

	// проверяем, что ethField - структура
	if ethField.Kind() != reflect.Struct {
		return nil, nil, fmt.Errorf("eth is not a struct, got %v", ethField.Kind())
	}

	// ищем поле "blockchain" внутри eth
	blockchainField := ethField.FieldByName("Blockchain")
	if !blockchainField.IsValid() {
		return nil, nil, fmt.Errorf("field 'blockchain' not found in Ethereum")
	}

	// ищем поле "txPool" внутри eth
	txPoolField := ethField.FieldByName("Txpool")
	if !txPoolField.IsValid() {
		return nil, nil, fmt.Errorf("field 'txPool' not found in Ethereum")
	}

	// возвращаем значения
	return blockchainField.Interface(), txPoolField.Interface(), nil
}

// F возвращает максимально допустимое количество византийских отказов в сети.
func (hp *HotStuffBackend) F() uint64 {
	return uint64(((len(hp.Validators.IndexToVal)) - 1) / 3)
}

// Gossip отправляет сообщение всем валидаторам кроме себя.
func (sb *HotStuffBackend) Gossip(vals *hottypes.ValidatorList, payload []byte) error {
	// вычисляем хэш сообщения
	hash := hotcrypto.RLPHash(payload)
	// добавляем хэш сообщения в кэш отправленных сообщений
	sb.sentMessages.Add(hash, true)
	// формируем множество адресатов для распространителя
	targets := make(map[common.Address]bool)
	for val, addr := range vals.ValToAddress {
		// исключаем из множества собственный адрес
		if vals.IndexToVal[sb.Self] != val {
			targets[addr] = true
		}
	}
	// если распространитель установлен и список адресатов не пустой
	if sb.broadcaster != nil && len(targets) > 0 {
		// находим пиры для отправки
		ps := sb.broadcaster.FindPeers(targets)
		// для каждого найденного пира
		for addr, p := range ps {
			// извлекаем сообщения известные для этого пира
			addrMsgs, ok := sb.knownMessages.Get(addr)
			var m *lru.ARCCache
			// если кэш для этого пира присутствует
			if ok {
				m, _ = addrMsgs.(*lru.ARCCache)
				// если мы уже отправляли этому пира это сообщение
				// (защита от повторной отправки)
				if _, k := m.Get(hash); k {
					// пропускаем отправку для данного пира
					continue
				}
				// если кэш для этого пира отсутствует
			} else {
				m, _ = lru.NewARC(inmemoryMessages)
			}
			// добавляем хэш отправленного сообщения для этого пира
			m.Add(hash, true)
			sb.knownMessages.Add(addr, m)
			// непосредственная отправка сообщения
			go func(addr common.Address, p consensus.Peer) {
				err := p.SendConsensus(hotcommon.HotStuffMsgCode, payload)
				if err != nil {
					sb.Logger.Debug("FAIL: Gossip to ", "addr", addr.String(), "msg", hex.EncodeToString(payload), "err", err)
				} else {
					sb.Logger.Debug("SUCCESS:Gossip to ", "addr", addr.String(), "msg", hex.EncodeToString(payload))
				}
			}(addr, p)
		}
	}
	return nil
}

// Broadcast отправляет сообщение всем валидаторам включая себя.
func (sb *HotStuffBackend) Broadcast(vals *hottypes.ValidatorList, payload []byte) error {
	// отправка сообщения остальным валидаторам
	sb.Gossip(vals, payload)
	// отправка самому себе
	go func() {
		err := sb.HotStuffEventMux.Post(payload)
		if err != nil {
			sb.Logger.Debug("FAIL:to broadcast msg myself", "err", err, "msg", hex.EncodeToString(payload))
		}
	}()
	return nil
}

// SendPeer отправляем сообщение указанному валидатору.
func (sb *HotStuffBackend) SendPeer(val *hottypes.Validator, payload []byte) error {
	// вычисляем хэш сообщения
	hash := hotcrypto.RLPHash(payload)
	// добавляем хэш сообщения в кэш отправленных сообщений
	sb.sentMessages.Add(hash, true)
	// формируем множество адресатов для распространителя
	targets := make(map[common.Address]bool)
	// извлекаем Ehereum адрес валидатора
	addr := sb.Validators.ValToAddress[*val]
	targets[addr] = true
	// если распространитель установлен и список адресатов не пустой
	if sb.broadcaster != nil && len(targets) > 0 {
		// находим пиры для отправки
		ps := sb.broadcaster.FindPeers(targets)
		p, ok := ps[addr]
		if !ok {
			return fmt.Errorf("peer %v not found", addr.String())
		}
		// извлекаем сообщения известные для этого пира
		addrMsgs, ok := sb.knownMessages.Get(addr)
		var m *lru.ARCCache
		// если кэш для этого пира присутствует
		if ok {
			m, _ = addrMsgs.(*lru.ARCCache)
			// если мы уже отправляли этому пира это сообщение
			// (защита от повторной отправки)
			if _, k := m.Get(hash); k {
				// пропускаем отправку для данного пира
				return fmt.Errorf("message with hash - %v already sent to peer - %v", hash, addr)
			}
			// если кэш для этого пира отсутствует
		} else {
			m, _ = lru.NewARC(inmemoryMessages)
		}
		// добавляем хэш отправленного сообщения для этого пира
		m.Add(hash, true)
		sb.knownMessages.Add(addr, m)
		// непосредственная отправка сообщения
		go func(addr common.Address, p consensus.Peer) {
			err := p.SendConsensus(hotcommon.HotStuffMsgCode, payload)
			if err != nil {
				sb.Logger.Debug("FAIL: Send to ", "addr", addr.String(), "msg", hex.EncodeToString(payload), "err", err)
			} else {
				sb.Logger.Debug("SUCCESS: Send to ", "addr", addr.String(), "msg", hex.EncodeToString(payload), "err", err)
			}
		}(addr, p)
	}
	return nil
}

// Commit выполняет финализацию блока и вставку его в блок-чейн.
func (sb *HotStuffBackend) Commit(proposal hottypes.Proposal) error {
	// извлекаем блок из Proposal
	block := proposal.(*types.Block)
	// выполняем вставку
	if _, err := sb.BlockChain.InsertChain([]*types.Block{block}); err != nil {
		sb.Logger.Crit("Failed to insert block!", "err", err)
		return err
	}
	sb.Logger.Info("Inserted block", "hash", block.Hash(), "parentHash", block.ParentHash(), "height", block.NumberU64())
	return nil
}

// Verify проверяет блок на валидность.
func (sb *HotStuffBackend) Verify(proposal hottypes.Proposal) error {
	// декларируем тип для проверки
	block, ok := proposal.(*types.Block)
	if !ok {
		sb.Logger.Error("Verify: can not get block from typee assertion:")
		return hotcommon.ErrInvalidProposal
	}

	// проверяем соответствие Merkle Root BlockHash
	txnHash := types.DeriveSha(block.Transactions(), new(trie.Trie))
	if txnHash != block.Header().TxHash {
		return hotcommon.ErrMismatchTxhashes
	}

	// проверяем хэш дядушек блока на соответствие установленному формату
	uncleHash := types.CalcUncleHash(block.Uncles())
	if uncleHash != hotcommon.NilUncleHash {
		return hotcommon.ErrInvalidUncleHash
	}

	// проверка заголовка блока
	header := block.Header()

	// проверка существование заголовка
	if header.Number == nil {
		return hotcommon.ErrUnknownBlock
	}
	// проверка поля nonce на соответствие установленному формату
	if header.Nonce != (hotcommon.EmptyBlockNonce) {
		return hotcommon.ErrInvalidNonce
	}
	// проверка поля mixdigest на соответствие установленному формату
	if header.MixDigest != hotcommon.HotStuffDigest {
		return hotcommon.ErrInvalidMixDigest
	}
	// проверка того что поле uncles блока заполнена заглушкой
	if header.UncleHash != hotcommon.NilUncleHash {
		return hotcommon.ErrInvalidUncleHash
	}
	// проверка того что поле текущей сложности заполнена заглушкой
	if header.Difficulty == nil || header.Difficulty.Cmp(hotcommon.DefaultDifficulty) != 0 {
		return hotcommon.ErrInvalidDifficulty
	}

	sb.Logger.Debug("Verify:Correct block", "hash", block.Hash(), "height", block.NumberU64(), "parentHash", block.ParentHash())

	return nil
}

// LastProposal возвращает последний блок в блок-чейне.
func (sb *HotStuffBackend) LastProposal() hottypes.Proposal {
	// возвращаем блок только с заголовком, так как содержимое для консенсуса не нужно
	return sb.BlockChain.CurrentBlock()
}

// BuildProposal создаёт новый блок. Транзакции берутся из пула транзакций клиента Geth.
func (sb *HotStuffBackend) BuildProposal(parentHash common.Hash, number *big.Int) (hottypes.Proposal, error) {
	sb.Logger.Debug("BuildProposal: starting block building...", parentHash)

	// извлекаем последний блок
	parent := sb.LastProposal().(*types.Block)

	// формируем заголовок нового блока
	header := &types.Header{
		ParentHash: parentHash,
		Time:       uint64(time.Now().Unix()),
		GasLimit:   sb.GasLimit,
		Coinbase:   common.Address{},
		Nonce:      hotcommon.EmptyBlockNonce,
		MixDigest:  hotcommon.HotStuffDigest,
		Difficulty: hotcommon.DefaultDifficulty,
		Number:     number,
	}

	// копия состояния последнего блока
	stateDB, _, err := sb.BlockChain.StateAt(parent.Root())
	if err != nil {
		return nil, fmt.Errorf("failed to create stateDB: %w", err)
	}

	gasPool := new(core.GasPool).AddGas(header.GasLimit) // пул газа
	pending, err := sb.TxPool.Pending()                  // пул транзакций
	if err != nil {
		return nil, err
	}
	var txs []*types.Transaction
	var receipts []*types.Receipt

	// для каждой транзакции в пуле
	for _, txList := range pending {
		for _, tx := range txList {
			// если лимит газа транзакций выше оставшегося газа в блоке
			if gasPool.Gas() < tx.Gas() {
				continue
			}
			// выполнение транзакции
			receipt, _, err := core.ApplyTransaction(
				sb.BlockChain.Config(),
				sb.BlockChain,
				nil,
				gasPool,
				stateDB,
				nil,
				header,
				tx,
				&header.GasUsed,
				vm.Config{},
				false,
				nil,
				false,
			)
			if err != nil {
				continue
			}
			// добавляем транзакцию и полученный результат
			txs = append(txs, tx)
			receipts = append(receipts, receipt)
		}
	}

	// вычисляем Merkle Root
	header.Root = stateDB.IntermediateRoot(sb.BlockChain.Config().IsEIP158(header.Number))
	header.UncleHash = hotcommon.NilUncleHash

	// собираем готовый блок
	block := types.NewBlock(
		header,
		txs,
		nil,
		receipts,
		trie.NewStackTrie(nil),
	)

	sb.Logger.Debug("BuildBlock: successfully built block", "hash", block.Hash(), "parentHash", block.ParentHash())

	return block, nil
}

// ExecuteBlock inmemory применяет блок к заданному состоянию.
// (используется для проверки двойных трат)
func (sb *HotStuffBackend) ExecuteBlock(parentState *state.StateDB, block *types.Block) *state.StateDB {
	// клонируем заданное состояние
	newState := parentState.Copy()
	// пул газа
	gasPool := new(core.GasPool).AddGas(block.GasLimit())

	// применяем все транзакции
	for _, tx := range block.Transactions() {
		_, _, err := core.ApplyTransaction(
			sb.BlockChain.Config(),
			sb.BlockChain,
			nil,
			gasPool,
			newState,
			nil,
			block.Header(),
			tx,
			new(uint64),
			vm.Config{},
			false,
			nil,
			false,
		)
		if err != nil {
			sb.Logger.Debug("ExecuteBlock: cannot apply transaction", "hash", block.Hash(), "parentHash", block.ParentHash(), "err", err)
			return nil
		}
	}

	sb.Logger.Debug("ExecuteBlock: successfully executed block", "hash", block.Hash(), "parentHash", block.ParentHash())

	// возвращаем новое состояние
	return newState
}
