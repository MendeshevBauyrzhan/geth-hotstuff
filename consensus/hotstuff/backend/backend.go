package backend

import (
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/consensus"
	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	hotcrypto "github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	hottypes "github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	istanbulcommon "github.com/ethereum/go-ethereum/consensus/istanbul/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethdb"
	"github.com/ethereum/go-ethereum/event"
	"github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/trie"
	lru "github.com/hashicorp/golang-lru"
)

const (
	// fetcherID идентифицирует что блок был получен от HotStuff Engine
	fetcherID        = "hotstuff"
	inmemoryPeers    = 40
	inmemoryMessages = 1024
)

var (
	nilUncleHash  = types.CalcUncleHash(nil)                 // Always Keccak256(RLP([])) as uncles are meaningless outside of PoW.
	nonceAuthVote = hexutil.MustDecode("0xffffffffffffffff") // Magic nonce number to vote on adding a new validator
	nonceDropVote = hexutil.MustDecode("0x0000000000000000") // Magic nonce number to vote on removing a validator.
)

// HotStuffBackend структура бэкенда протокола HotStuff
type HotStuffBackend struct {
	// конфиг консенсуса
	Config *hotcommon.Config

	// пара ключей
	SecretKey *hotcrypto.SecretKey
	// адрес самого узла
	Self uint64
	Vals hottypes.ValidatorSet

	pacemaker Pacemaker
	// флаг запуска ядра
	pacemakerStarted bool
	// мьютекс доступа к переменным ядра
	pacemakerMu sync.RWMutex

	// мультиплексор событий по типу
	hotstuffEventMux *event.TypeMux
	// логгер
	logger log.Logger

	// читатель блок-чейна по заголовкам блоков
	Chain consensus.ChainHeaderReader

	// инъекция логики клиента
	// currentBlock возвращает последний утверждённый блок а также адрес валидатора который утвердил блок
	currentBlock func() *types.Block
	db           ethdb.Database
	// hasHadBlock проверяет помечен ли хэш данного блока как не валидный по правилам клиента.
	hasBadBlock func(db ethdb.Reader, hash common.Hash) bool

	// канал передачи утвержденного блока
	commitCh chan *types.Block
	// хэш блока который предложил данный узел в текущем раунде
	proposedBlockHash common.Hash
	// мьютекс финализации
	sealMu sync.Mutex

	// распространитель сообщений
	broadcaster consensus.Broadcaster

	// кэш полученных сообщений (хранит отображение адресов на сообщения)
	recentMessages *lru.ARCCache
	// кэш известных сообщений (хранит хэши полученных сообщений)
	knownMessages *lru.ARCCache
	QCStorage     *QCStorage
}

func (sb *HotStuffBackend) EventMux() *event.TypeMux {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) Broadcast(vals *hottypes.ValidatorSet, payload []byte) error {
	//TODO implement me
	panic("implement me")
}

// SendPeer отправка сообщения конкретному пиру
func (sb *HotStuffBackend) SendPeer(val *hottypes.Validator, payload []byte) error {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) Gossip(vals *hottypes.ValidatorSet, code uint64, payload []byte) error {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) Commit(proposal hottypes.Proposal, sequence uint64) error {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) Verify(proposal hottypes.Proposal) (time.Duration, error) {
	// деклрарируем тип для проверки
	block, ok := proposal.(*types.Block)
	if !ok {
		sb.logger.Error("BFT: invalid block proposal", "proposal", proposal)
		return 0, hotcommon.ErrInvalidProposal
	}

	// проверяем блок по реестру клиента не валидных блоков
	if sb.HasBadProposal(block.Hash()) {
		sb.logger.Warn("BFT: bad block proposal", "proposal", proposal)
		return 0, core.ErrBlacklistedHash
	}

	// проверяем соответствие Merkle Root Hash
	txnHash := types.DeriveSha(block.Transactions(), new(trie.Trie))
	if txnHash != block.Header().TxHash {
		return 0, istanbulcommon.ErrMismatchTxhashes
	}

	uncleHash := types.CalcUncleHash(block.Uncles())
	if uncleHash != nilUncleHash {
		return 0, hotcommon.ErrInvalidUncleHash
	}

	// проверка заголовка блока
	err := sb.VerifyHeader(sb.Chain, block.Header(), false)
	// если блок не укладывается во временное окно
	if err == consensus.ErrFutureBlock {
		return time.Until(time.Unix(int64(block.Header().Time), 0)), consensus.ErrFutureBlock
	}

	return 0, err
}

func (sb *HotStuffBackend) LastProposal() (hottypes.Proposal, hottypes.Validator) {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) HasPropsal(hash common.Hash, number uint64) bool {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) HasBadProposal(hash common.Hash) bool {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) CheckDoubleSpend(proposal hottypes.Proposal) error {

}
