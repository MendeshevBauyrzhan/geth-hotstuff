package types

import (
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/core/types"
)

// QC структура сертификата кворума.
type QC struct {
	// номер раунда на который ссылается сертификат
	PreviousViewNumber uint64
	// номер раунда в котором был собран сертификат
	CurrentViewNumber uint64
	// хэш блока на который ссылается сертификат
	BlockHash common.Hash
	// множество валидаторов которые подписали сертификат
	ValIndexes []uint64
	// сжатое представление агрегата подписей
	Signature []byte
}

// Expands выполняет проверку того что сертификат кворума расширяет заданный слот.
func (qc *QC) Expands(rs *RoundSlot) bool {
	return qc.PreviousViewNumber == rs.UsedViewNumber && qc.BlockHash == rs.BlockHash
}

// IsSame выполняет проверку идентичности двух QC.
// (до вызова необходимо провести валидность обоих QC)
func (qc *QC) IsSame(qc2 *QC) bool {
	// множество валидаторов и подпись могут быть разными
	return qc.BlockHash == qc2.BlockHash && qc.PreviousViewNumber == qc2.PreviousViewNumber &&
		qc.CurrentViewNumber == qc2.CurrentViewNumber
}

// NewQC возвращает новый сертификат кворума.
func NewQC(twoFplusOne uint64) *QC {
	return &QC{
		ValIndexes: make([]uint64, 0, twoFplusOne),
	}
}

// BytesForCrypter возвращает сериализованное представление сообщения.
func (qc *QC) BytesForCrypter() ([]byte, error) {
	data := crypto.RLPHash([]interface{}{qc.PreviousViewNumber, qc.BlockHash, qc.CurrentViewNumber})
	return data[:], nil
}

// Domain возвращает код сообщения.
func (qc *QC) Domain() crypto.Domain {
	return crypto.DomainVote
}

// RoundSlot структура данных хранящаяся для одного раунда.
type RoundSlot struct {
	// сертификат кворума
	QC *QC
	// хэш блока
	BlockHash common.Hash
	// блок (после коммита в блок-чейн можно очистить)
	Proposal Proposal
	// высота блока в блок-чейне
	Height uint64
	// номер раунда
	UsedViewNumber uint64
	// подпись
	Signature []byte
}

// NewRoundSlot возвращает новый слот раунда.
func NewRoundSlot(twoFplusOne uint64) *RoundSlot {
	return &RoundSlot{
		QC: NewQC(twoFplusOne),
	}
}

// Proposal интерфейс предложения протокола HotStuff.
type Proposal interface {
	// Number возвращает высоту предложения.
	Number() *big.Int
	// Hash возвращает хэш предложения.
	Hash() common.Hash
}

// требуем чтобы блок Ethereum соответствовал Proposal (иначе код не скомпилируется).
var _ Proposal = &types.Block{}
