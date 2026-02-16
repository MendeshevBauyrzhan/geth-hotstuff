package types

import (
	"bytes"
	"io"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// ProposeBlock как Vote но содержит сам блок вместо хэша.
// Отправляется лидером единожды в начале раунда.
type ProposeBlock struct {
	Proposal Proposal
}

// Vote структура данных голоса за QC
type Vote struct {
	BlockHash common.Hash
}

// QC структура данных сертификата кворума
type QC struct {
	ViewNumber        uint64
	PreviousBlockHash common.Hash
	ValIndexes        []uint64
	Sig               crypto.Signature
}

// прежде чем вызывать следует проверить валидность обоих QC
func (qc *QC) IsSame(qc2 *QC) bool {
	return qc.PreviousBlockHash == qc2.PreviousBlockHash && qc.ViewNumber == qc2.ViewNumber
}

// QCExtra описывает значение которое храниться в QCLedger
type QCExtra struct {
	QC         *QC
	Hash       common.Hash
	Proposal   Proposal
	Height     uint64
	ViewNumber uint64
}

func NewQCExtra(nVal uint64) *QCExtra {
	return &QCExtra{
		QC: NewQC(nVal),
	}
}

func NewQC(nVal uint64) *QC {
	return &QC{
		ValIndexes: make([]uint64, 0, nVal),
	}
}

func (qc *QC) BytesForCrypter() []byte {
	// подписываются лишь часть сообщения зависящая от его типа
	// и раунд консенсуса
	buf := new(bytes.Buffer)
	err := rlp.Encode(buf, []interface{}{qc.ViewNumber, qc.PreviousBlockHash})
	if err != nil {
		return nil
	}
	return buf.Bytes()
}

func (qc *QC) Domain() crypto.Domain {
	return crypto.DomainVote
}

// Proposal интерфейс блока предоставляемого движку консенсуса.
type Proposal interface {
	// Number возвращает высоту (порядковый номер) блока.
	Number() *big.Int
	// Hash возвращает хэш блока
	Hash() common.Hash
	EncodeRLP(w io.Writer) error
	DecodeRLP(s *rlp.Stream) error
}

var _ Proposal = &types.Block{}
