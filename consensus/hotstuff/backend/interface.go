package backend

import (
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/validator"
	"github.com/ethereum/go-ethereum/event"
)

// Backend предоставляет geth/quorum специфичные методы для Core
type Backend interface {
	// Address возвращает адрес текущего узла
	// (для HotStuff нужно чтобы был публичный BLS ключ)
	Address() common.Address

	// Validators возвращает множество валидаторов
	Validators(proposal ibfttypes.ibfttypes) validator.ValidatorSet

	// EventMux возвращает используемый мьютекс отправки/приемы событий
	EventMux() *event.TypeMux

	// Broadcast отправка сообщения всем валидаторам включая себя
	Broadcast(valSet validator.ValidatorSet, code uint64, payload []byte) error

	// Gossip отправляем сообщение всем валидаторам кроме себя
	Gossip(valSet validator.ValidatorSet, code uint64, payload []byte) error

	// Commit сливает утвержденный блок в блок-чейн
	Commit(proposal ibfttypes.Proposal, seals [][]byte, round *big.Int) error

	// Verify проверяет блок на валидность по правилам консенсуса.
	// Если проверка вернула consensus.ErrFutureBlock то возвращается также
	// разница между текущим системным временем и временной меткой проверенного блока
	Verify(ibfttypes.Proposal) (time.Duration, error)

	// Sign signs input data with the backend's private key
	Sign([]byte) ([]byte, error)

	// SignWithoutHashing sign input data with the backend's private key without hashing the input data
	SignWithoutHashing([]byte) ([]byte, error)

	// CheckSignature verifies the signature by checking if it's signed by
	// the given validator
	CheckSignature(data []byte, addr common.Address, sig []byte) error

	// LastProposal возвращает последний утверждённый блок а также адрес валидатора
	// который утвердил блок
	LastProposal() (ibfttypes.Proposal, common.Address)

	// HasPropsal проверяет есть ли этот блок в блок-чейне
	HasPropsal(hash common.Hash, number *big.Int) bool

	// GetProposer возвращает адрес валидатора который утвердил блока на заданной высоте
	GetProposer(number uint64) common.Address

	// ParentValidators returns the validator set of the given proposal's parent block
	ParentValidators(proposal ibfttypes.Proposal) validator.ValidatorSet

	// HasBadProposal returns whether the block with the hash is a bad block
	HasBadProposal(hash common.Hash) bool

	Close() error

	// IsQBFTConsensus checks qbftBlock fork block and returns if it should be enabled
	IsQBFTConsensusAt(*big.Int) bool

	// StartQBFTConsensus stops existing legacy ibft consensus and starts the new qbft consensus
	StartQBFTConsensus() error
}
