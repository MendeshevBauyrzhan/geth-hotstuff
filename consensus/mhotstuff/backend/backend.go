package backend

import (
	"bytes"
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
	"github.com/ethereum/go-ethereum/eth"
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

	BlockChain *core.BlockChain
	TxPool     *core.TxPool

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
func NewHotStuffBackend(stack *node.Node, ethapi ethapi.Backend) *HotStuffBackend {
	logger := log.New("module", "backend")
	logger.Info("Initializing hotstuff backend")

	// получаем блок-чейн и пул транзакций через рефлексию
	ethbackend := ethapi.(*eth.EthAPIBackend)
	blockchainObj, err := getPrivateField(ethbackend, "blockchain")
	if err != nil {
		return nil
	}
	blockchain, ok := blockchainObj.(*core.BlockChain)
	if !ok {
		return nil
	}
	// достаём txpool
	txpoolObj, err := getPrivateField(ethbackend, "txpool")
	if err != nil {
		return nil
	}
	txpool, ok := txpoolObj.(*core.TxPool)
	if !ok {
		return nil
	}

	// получаем ранее созданный бэкенд
	backend, ok := blockchain.Engine().(*HotStuffBackend)
	if !ok {
		logger.Crit("Invalid HotStuff Engine!")
		return nil
	}

	backend.knownMessages = new(lru.ARCCache)
	backend.sentMessages = new(lru.ARCCache)
	backend.HotStuffEventMux = new(event.TypeMux)

	backend.BlockChain = blockchain
	backend.TxPool = txpool

	// чтение генезис блока
	genesisBlock, err := ethapi.BlockByNumber(nil, 0)
	if err != nil {
		logger.Crit("Failed to get genesis block", "err", err)
		return nil
	}

	// получение конфигурации цепочки
	config := ethapi.ChainConfig().MHotStuff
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
			return nil
		}
		val := hottypes.Validator{PublicKey: pk}
		backend.Validators.IndexToVal[uint64(i)] = val
		backend.Validators.ValToAddress[val] = common.HexToAddress(rawval.Address)
	}

	// извлечение BLS приватного ключа
	datadir := filepath.Join(stack.Config().DataDir, "geth", "blskeystore")
	keyStore := hotcrypto.NewBLSKeyStore(datadir, hotcrypto.StandardScryptN, hotcrypto.StandardScryptP)
	// пароль из переменной окружения
	password := os.Getenv("BLS_PASSWORD")
	_sk, _pk, err := keyStore.LoadKey(password)
	if err != nil {
		logger.Crit("Failed to load key", "err", err)
		return nil
	}
	// записываем секретный ключ
	backend.SecretKey.Sk = _sk

	// находим собственный индекс в списке валидаторов
	backend.Self = -1 // невалидный индекс
	for key, value := range backend.Validators.IndexToVal {
		compressedValue, _ := value.PublicKey.Compress()
		if bytes.Equal(compressedValue, _pk.Compress()) {
			backend.Self = key
			break
		}
	}
	// если нашего публичного ключа нет в списке валидаторов
	if backend.Self == -1 {
		logger.Crit("Failed to find self", "err", err)
		return nil
	}

	// открытие QCStorage
	backend.QCStorage = db.NewQCStorage(stack.Config().DataDir, genesisBlock.Hash())
	backend.QCStorage.TwoFPlusOne = backend.F()

	// создаем логгер
	backend.Logger = log.New("module", "hotstuff", "index", backend.Self)

	return backend
}

func getPrivateField(obj interface{}, fieldName string) (interface{}, error) {
	val := reflect.ValueOf(obj)
	// Разыменовываем указатель если нужно
	if val.Kind() == reflect.Ptr {
		val = val.Elem()
	}
	// Получаем поле по имени
	field := val.FieldByName(fieldName)
	if !field.IsValid() {
		return nil, fmt.Errorf("field not found: " + fieldName)
	}
	// Даже для неэкспортируемых полей можем получить значение
	return field.Interface(), nil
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
			go p.SendConsensus(hotcommon.HotStuffMsgCode, payload)
		}
	}
	return nil
}

// Broadcast отправляет сообщение всем валидаторам включая себя.
func (sb *HotStuffBackend) Broadcast(vals *hottypes.ValidatorList, payload []byte) error {
	// отправка сообщения остальным валидаторам
	sb.Gossip(vals, payload)
	// отправка самому себе
	msg := hottypes.MessageEvent{
		Code:    hotcommon.HotStuffMsgCode,
		Payload: payload,
	}
	go sb.HotStuffEventMux.Post(msg)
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
			return fmt.Errorf("peer %v not found", addr)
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
		go p.SendConsensus(hotcommon.HotStuffMsgCode, payload)
	}
	return nil
}

// Commit выполняет финализацию блока и вставку его в блок-чейн.
func (sb *HotStuffBackend) Commit(proposal hottypes.Proposal, parentHash common.Hash, height uint64) error {
	// извлекаем блок из Proposal
	block := proposal.(*types.Block)
	header := block.Header()
	// устанавливаем высоту вставки
	header.Number = new(big.Int).SetUint64(height)
	header.ParentHash = parentHash
	// выполняем вставку
	if _, err := sb.BlockChain.InsertChain([]*types.Block{block}); err != nil {
		log.Crit("Failed to insert block!", "err", err)
		return err
	}
	log.Info("Inserted block", "hash", block.Hash(), "parentHash", block.ParentHash(), "height", block.NumberU64())
	return nil
}

// Verify проверяет блок на валидность.
func (sb *HotStuffBackend) Verify(proposal hottypes.Proposal) error {
	// декларируем тип для проверки
	block, ok := proposal.(*types.Block)
	if !ok {
		sb.Logger.Error("HotStuff: invalid block proposal", "proposal", proposal)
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

	return nil
}

// LastProposal возвращает последний блок в блок-чейне.
func (sb *HotStuffBackend) LastProposal() hottypes.Proposal {
	// возвращаем блок только с заголовком, так как содержимое для консенсуса не нужно
	return types.NewBlock(sb.BlockChain.CurrentHeader(), nil, nil, nil, nil)
}

// BuildProposal создаёт новый блок. Транзакции берутся из пула транзакций клиента Geth.
func (sb *HotStuffBackend) BuildProposal(parentHash common.Hash) (hottypes.Proposal, error) {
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
			// Любая ошибка = double spend или invalid tx
			return nil
		}
	}
	// возвращаем новое состояние
	return newState
}
