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

// message cache size
const inmemoryMessages = 1024

// HotStuffBackend implements Backend.
type HotStuffBackend struct {
	// logger
	Logger log.Logger

	// validator's secret key
	SecretKey *hotcrypto.SecretKey
	// validator index in the validator list
	Self uint64
	// list of validators
	Validators *hottypes.ValidatorList

	// event bus for consensus messages
	HotStuffEventMux *event.TypeMux
	// message broadcaster
	broadcaster consensus.Broadcaster

	BlockChain  *core.BlockChain
	TxPool      *core.TxPool
	GenesisHash common.Hash

	// minimum timeout
	MinTimeout time.Duration
	// maximum timeout
	MaxTimeout time.Duration
	// increment per validator
	DeltaTimeout time.Duration

	// cache of known messages
	knownMessages *lru.ARCCache
	// cache of sent messages
	sentMessages *lru.ARCCache
	// QC chain
	QCStorage *db.QCStorage
	GasLimit  uint64
}

// NewHotStuffBackend initializes
func NewHotStuffBackend(stack *node.Node, ethapi ethapi.Backend) (*HotStuffBackend, error) {
	logger := log.New("module", "backend")
	logger.Info("Initializing hotstuff backend")

	backend := ethapi.Engine().(*HotStuffBackend)

	// extract blockchain, txpool
	blockchain, txpool, err := GetEthComponents(ethapi)
	if err != nil {
		return nil, err
	}
	backend.BlockChain = blockchain.(*core.BlockChain)
	backend.TxPool = txpool.(*core.TxPool)

	backend.knownMessages, _ = lru.NewARC(inmemoryMessages)
	backend.sentMessages, _ = lru.NewARC(inmemoryMessages)
	backend.HotStuffEventMux = new(event.TypeMux)

	// read genesis block
	genesisBlock, err := ethapi.BlockByNumber(nil, 0)
	if err != nil {
		logger.Crit("Failed to get genesis block", "err", err)
		return nil, err
	}

	// get chain configuration
	config := ethapi.ChainConfig().MHotStuff
	if config == nil {
		logger.Error("Failed to get config for hotstuff backend")
		return nil, fmt.Errorf("failed to get mhotstuff chain config")
	}
	backend.GasLimit = genesisBlock.GasLimit()
	backend.MinTimeout = time.Duration(config.MinTimeout) * time.Millisecond
	backend.MaxTimeout = time.Duration(config.MaxTimeout) * time.Millisecond
	backend.DeltaTimeout = time.Duration(config.DeltaTimeout) * time.Millisecond

	// get validator list
	backend.Validators = hottypes.NewValidatorSet()
	for i, rawval := range config.Validators {
		// extract public key
		pk, err := hotcrypto.DerivePublicKeyFromString(rawval.BLSPubKey)
		if err != nil {
			log.Crit("Failed to derive public key from validator", "err", err)
			return nil, err
		}
		val := hottypes.Validator{PublicKey: pk}
		backend.Validators.IndexToVal[uint64(i)] = val
	}

	// extract BLS private key
	datadir := filepath.Join(stack.Config().DataDir, "geth", "blskeystore")
	keyStore := hotcrypto.NewBLSKeyStore(datadir, hotcrypto.StandardScryptN, hotcrypto.StandardScryptP)
	// password from environment variable
	password := os.Getenv("BLS_PASSWORD")
	_sk, _pk, err := keyStore.LoadKey(password)
	if err != nil {
		logger.Crit("Failed to load key", "err", err)
		return nil, err
	}
	// write secret key
	backend.SecretKey = new(hotcrypto.SecretKey)
	backend.SecretKey.Sk = _sk

	// find own index in the validator list
	isFound := false
	for key, value := range backend.Validators.IndexToVal {
		compressedValue, _ := value.PublicKey.Compress()
		if bytes.Equal(compressedValue, _pk.Compress()) {
			backend.Self = key
			isFound = true
			break
		}
	}
	// if our public key is not in the validator list
	if !isFound {
		logger.Crit("Failed to find self", "err", err)
		return nil, err
	}

	// verify that we can sign and verify a message:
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

	// open QCStorage
	backend.QCStorage, err = db.NewQCStorage(stack.Config().DataDir, backend.GenesisHash, backend.F())
	if err != nil {
		logger.Crit("Failed to create QC storage", "err", err)
		return nil, err
	}
	backend.QCStorage.TwoFPlusOne = backend.F()

	logger.Debug("Network F: ", backend.F())

	// create logger
	backend.Logger = log.New("module", "hotstuff", "index", backend.Self)
	backend.Logger.Info("Initialized hotstuff backend successfully")

	return backend, nil
}

func (hp *HotStuffBackend) HandOverPeers(stack *node.Node) {
	addrs, _ := getAddressesFromStaticNodes(stack.Config().DataDir)
	for i, val := range hp.Validators.IndexToVal {
		hp.Validators.ValToAddress[val] = addrs[i]
	}
}

// GetEthComponents extracts blockchain and txPool from ethapi.Backend
func GetEthComponents(backend ethapi.Backend) (blockchain interface{}, txPool interface{}, err error) {
	// get backend value
	backendVal := reflect.ValueOf(backend)

	// dereference pointer
	if backendVal.Kind() == reflect.Ptr {
		if backendVal.IsNil() {
			return nil, nil, fmt.Errorf("backend is nil")
		}
		backendVal = backendVal.Elem()
	}

	// check that it is a struct
	if backendVal.Kind() != reflect.Struct {
		return nil, nil, fmt.Errorf("expected struct, got %v", backendVal.Kind())
	}

	// look for "eth" field in EthAPIBackend
	ethField := backendVal.FieldByName("Eth")
	if !ethField.IsValid() {
		return nil, nil, fmt.Errorf("field 'eth' not found in EthAPIBackend")
	}

	// dereference pointer to Ethereum
	if ethField.Kind() == reflect.Ptr {
		if ethField.IsNil() {
			return nil, nil, fmt.Errorf("eth field is nil")
		}
		ethField = ethField.Elem()
	}

	// check that ethField is a struct
	if ethField.Kind() != reflect.Struct {
		return nil, nil, fmt.Errorf("eth is not a struct, got %v", ethField.Kind())
	}

	// look for "blockchain" field inside eth
	blockchainField := ethField.FieldByName("Blockchain")
	if !blockchainField.IsValid() {
		return nil, nil, fmt.Errorf("field 'blockchain' not found in Ethereum")
	}

	// look for "txPool" field inside eth
	txPoolField := ethField.FieldByName("Txpool")
	if !txPoolField.IsValid() {
		return nil, nil, fmt.Errorf("field 'txPool' not found in Ethereum")
	}

	// return values
	return blockchainField.Interface(), txPoolField.Interface(), nil
}

// F returns the maximum allowed number of Byzantine faults in the network.
func (hp *HotStuffBackend) F() uint64 {
	return uint64(((len(hp.Validators.IndexToVal)) - 1) / 3)
}

// Gossip sends a message to all validators except itself.
func (sb *HotStuffBackend) Gossip(vals *hottypes.ValidatorList, payload []byte) error {
	// compute message hash
	hash := hotcrypto.RLPHash(payload)
	// add message hash to sent messages cache
	sb.sentMessages.Add(hash, true)
	// build target set for broadcaster
	targets := make(map[common.Address]bool)
	for val, addr := range vals.ValToAddress {
		// exclude own address from the set
		if vals.IndexToVal[sb.Self] != val {
			targets[addr] = true
		}
	}
	// if broadcaster is set and target list is not empty
	if sb.broadcaster != nil && len(targets) > 0 {
		// find peers to send to
		ps := sb.broadcaster.FindPeers(targets)
		// for each found peer
		for addr, p := range ps {
			// retrieve messages known for this peer
			addrMsgs, ok := sb.knownMessages.Get(addr)
			var m *lru.ARCCache
			// if cache for this peer exists
			if ok {
				m, _ = addrMsgs.(*lru.ARCCache)
				// if we have already sent this message to this peer
				// (protection against duplicate sending)
				if _, k := m.Get(hash); k {
					// skip sending for this peer
					continue
				}
				// if cache for this peer does not exist
			} else {
				m, _ = lru.NewARC(inmemoryMessages)
			}
			// add hash of sent message for this peer
			m.Add(hash, true)
			sb.knownMessages.Add(addr, m)
			// direct message sending
			go func(addr common.Address, p consensus.Peer) {
				err := p.SendConsensus(hotcommon.HotStuffMsgCode, payload)
				if err != nil {
					sb.Logger.Debug("FAIL: Gossip to ", "addr", addr.String(), "msg", hex.EncodeToString(payload), "err", err)
				}
			}(addr, p)
		}
	}
	return nil
}

// Broadcast sends a message to all validators including itself.
func (sb *HotStuffBackend) Broadcast(vals *hottypes.ValidatorList, payload []byte) error {
	// send message to other validators
	sb.Gossip(vals, payload)
	// send to self
	go func() {
		err := sb.HotStuffEventMux.Post(payload)
		if err != nil {
			sb.Logger.Debug("FAIL:to broadcast msg myself", "err", err, "msg", hex.EncodeToString(payload))
		}
	}()
	return nil
}

// SendPeer sends a message to the specified validator.
func (sb *HotStuffBackend) SendPeer(val *hottypes.Validator, payload []byte) error {
	// compute message hash
	hash := hotcrypto.RLPHash(payload)
	// add message hash to sent messages cache
	sb.sentMessages.Add(hash, true)
	// build target set for broadcaster
	targets := make(map[common.Address]bool)
	// extract Ethereum address of validator
	addr := sb.Validators.ValToAddress[*val]
	targets[addr] = true
	// if broadcaster is set and target list is not empty
	if sb.broadcaster != nil && len(targets) > 0 {
		// find peers to send to
		ps := sb.broadcaster.FindPeers(targets)
		p, ok := ps[addr]
		if !ok {
			return fmt.Errorf("peer %v not found", addr.String())
		}
		// retrieve messages known for this peer
		addrMsgs, ok := sb.knownMessages.Get(addr)
		var m *lru.ARCCache
		// if cache for this peer exists
		if ok {
			m, _ = addrMsgs.(*lru.ARCCache)
			// if we have already sent this message to this peer
			// (protection against duplicate sending)
			if _, k := m.Get(hash); k {
				// skip sending for this peer
				return fmt.Errorf("message with hash - %v already sent to peer - %v", hash, addr)
			}
			// if cache for this peer does not exist
		} else {
			m, _ = lru.NewARC(inmemoryMessages)
		}
		// add hash of sent message for this peer
		m.Add(hash, true)
		sb.knownMessages.Add(addr, m)
		// direct message sending
		go func(addr common.Address, p consensus.Peer) {
			err := p.SendConsensus(hotcommon.HotStuffMsgCode, payload)
			if err != nil {
				sb.Logger.Debug("FAIL: Send to ", "addr", addr.String(), "err", err)
			}
		}(addr, p)
	}
	return nil
}

// Commit finalizes the block and inserts it into the blockchain.
func (sb *HotStuffBackend) Commit(proposal hottypes.Proposal) error {
	// extract block from Proposal
	block := proposal.(*types.Block)
	// perform insertion
	if _, err := sb.BlockChain.InsertChain([]*types.Block{block}); err != nil {
		sb.Logger.Crit("Failed to insert block!", "err", err)
		return err
	}
	return nil
}

// Verify checks the block for validity.
func (sb *HotStuffBackend) Verify(proposal hottypes.Proposal) error {
	// declare type for verification
	block, ok := proposal.(*types.Block)
	if !ok {
		sb.Logger.Error("Verify: can not get block from type assertion:")
		return hotcommon.ErrInvalidProposal
	}

	// verify Merkle Root BlockHash matches
	txnHash := types.DeriveSha(block.Transactions(), new(trie.Trie))
	if txnHash != block.Header().TxHash {
		return hotcommon.ErrMismatchTxhashes
	}

	// verify block uncle hash matches the expected format
	uncleHash := types.CalcUncleHash(block.Uncles())
	if uncleHash != hotcommon.NilUncleHash {
		return hotcommon.ErrInvalidUncleHash
	}

	// block header verification
	header := block.Header()

	// check header existence
	if header.Number == nil {
		return hotcommon.ErrUnknownBlock
	}
	// verify nonce field matches the expected format
	if header.Nonce != (hotcommon.EmptyBlockNonce) {
		return hotcommon.ErrInvalidNonce
	}
	// verify mixdigest field matches the expected format
	if header.MixDigest != hotcommon.HotStuffDigest {
		return hotcommon.ErrInvalidMixDigest
	}
	// verify that the block's uncles field is filled with a placeholder
	if header.UncleHash != hotcommon.NilUncleHash {
		return hotcommon.ErrInvalidUncleHash
	}
	// verify that the current difficulty field is filled with a placeholder
	if header.Difficulty == nil || header.Difficulty.Cmp(hotcommon.DefaultDifficulty) != 0 {
		return hotcommon.ErrInvalidDifficulty
	}

	return nil
}

// LastProposal returns the last block in the blockchain.
func (sb *HotStuffBackend) LastProposal() hottypes.Proposal {
	// return block with header only, as content is not needed for consensus
	return sb.BlockChain.CurrentBlock()
}

// BuildProposal creates a new block. Transactions are taken from the Geth client's transaction pool.
func (sb *HotStuffBackend) BuildProposal(parentHash common.Hash, number *big.Int) (hottypes.Proposal, error) {
	pendingTxCount, _ := sb.TxPool.Stats()
	if pendingTxCount == 0 {
		return nil, fmt.Errorf("no pending transactions")
	}

	parent := sb.LastProposal().(*types.Block)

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

	stateDB, _, err := sb.BlockChain.StateAt(parent.Root())
	if err != nil {
		return nil, fmt.Errorf("failed to create stateDB: %w", err)
	}

	gasPool := new(core.GasPool).AddGas(header.GasLimit)
	pending, err := sb.TxPool.Pending()
	if err != nil {
		return nil, err
	}

	var txs []*types.Transaction
	var receipts []*types.Receipt
	var gasUsed uint64

	for _, txList := range pending {
		for _, tx := range txList {
			if gasPool.Gas() < tx.Gas() {
				continue
			}
			receipt, _, err := core.ApplyTransaction(
				sb.BlockChain.Config(),
				sb.BlockChain,
				nil,
				gasPool,
				stateDB,
				nil,
				header,
				tx,
				&gasUsed,
				vm.Config{},
				false,
				nil,
				false,
			)
			if err != nil {
				continue
			}
			txs = append(txs, tx)
			receipts = append(receipts, receipt)
		}
	}

	header.GasUsed = gasUsed
	header.UncleHash = hotcommon.NilUncleHash
	header.Root = stateDB.IntermediateRoot(sb.BlockChain.Config().IsEIP158(header.Number))

	header.TxHash = types.DeriveSha(types.Transactions(txs), trie.NewStackTrie(nil))
	header.ReceiptHash = types.DeriveSha(types.Receipts(receipts), trie.NewStackTrie(nil))

	// Now the block is created with the correct header
	block := types.NewBlock(
		header,
		txs,
		nil,
		receipts,
		trie.NewStackTrie(nil),
	)

	return block, nil
}

// ExecuteBlock applies the block to the given state in-memory.
// (used for double-spend verification)
func (sb *HotStuffBackend) ExecuteBlock(parentState *state.StateDB, block *types.Block) *state.StateDB {
	newState := parentState.Copy()
	gasPool := new(core.GasPool).AddGas(block.GasLimit())

	var gasUsed uint64 // ← added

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
			&gasUsed, // ← pass pointer
			vm.Config{},
			false,
			nil,
			false,
		)
		if err != nil {
			sb.Logger.Warn("ExecuteBlock: cannot apply transaction", "hash", block.Hash(), "err", err)
			return nil
		}
	}
	return newState
}
