package types

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// QC структура сертификата кворума.
type QC struct {
	// номер раунда на который ссылается сертификат
	PreviousViewNumber uint64
	// хэш блока на который ссылается сертификат
	BlockHash common.Hash
	// множество валидаторов которые подписали сертификат
	ValIndexes []uint64
	// сжатое представление агрегата подписей
	Signature []byte
}

func (qc *QC) String() string {
	buf := new(bytes.Buffer)
	buf.WriteString("QC = ")
	buf.WriteString(fmt.Sprintf("pvn: %d | ", qc.PreviousViewNumber))
	buf.WriteString(fmt.Sprintf("bh: %s | ", qc.BlockHash.Hex()))
	buf.WriteString(fmt.Sprintf("vi: %v | ", qc.ValIndexes))
	buf.WriteString(fmt.Sprintf("sig: %s", hex.EncodeToString(qc.Signature)))
	return buf.String()
}

// Expands выполняет проверку того что сертификат кворума расширяет заданный слот.
func (qc *QC) Expands(rs *RoundSlot) bool {
	return qc.PreviousViewNumber == rs.UsedViewNumber && qc.BlockHash == rs.BlockHash
}

// IsSame выполняет проверку идентичности двух QC.
// (до вызова необходимо провести валидность обоих QC)
func (qc *QC) IsSame(qc2 *QC) bool {
	// множество валидаторов и подпись могут быть разными
	return qc.BlockHash == qc2.BlockHash && qc.PreviousViewNumber == qc2.PreviousViewNumber
}

// NewQC возвращает новый сертификат кворума.
func NewQC(twoFplusOne uint64) *QC {
	return &QC{
		ValIndexes: make([]uint64, 0, twoFplusOne),
	}
}

// BytesForCrypter возвращает сериализованное представление сообщения.
func (qc *QC) BytesForCrypter() ([]byte, error) {
	data := crypto.RLPHash([]interface{}{qc.PreviousViewNumber, qc.BlockHash})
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

func (rs *RoundSlot) String() string {
	buf := new(bytes.Buffer)
	buf.WriteString("RoundSlot = ")

	buf.WriteString(fmt.Sprintf("h: %d | ", rs.Height))
	buf.WriteString(fmt.Sprintf("bh: %s | ", rs.BlockHash.Hex()))
	buf.WriteString(fmt.Sprintf("uvn: %d | ", rs.UsedViewNumber))
	buf.WriteString(fmt.Sprintf("sig: %s | ", hex.EncodeToString(rs.Signature)))

	if rs.QC != nil {
		buf.WriteString("\n")
		buf.WriteString(rs.QC.String())
	} else {
		buf.WriteString("QC: nil")
	}
	return buf.String()
}

func (rs *RoundSlot) EncodeRLP(w io.Writer) error {
	var enc struct {
		QC             QC
		BlockHash      common.Hash
		Block          *types.Block `rlp:"nil"`
		Height         uint64
		UsedViewNumber uint64
		Signature      []byte
	}

	if rs.QC == nil {
		return fmt.Errorf("QC is nil")
	}
	enc.QC = *rs.QC

	if rs.Proposal != nil {
		block, ok := rs.Proposal.(*types.Block)
		if !ok {
			return fmt.Errorf("invalid proposal type: %T", rs.Proposal)
		}
		enc.Block = block
	}

	enc.BlockHash = rs.BlockHash
	enc.Height = rs.Height
	enc.UsedViewNumber = rs.UsedViewNumber
	enc.Signature = rs.Signature

	return rlp.Encode(w, enc)
}

func (rs *RoundSlot) DecodeRLP(stream *rlp.Stream) error {
	var dec struct {
		QC             QC
		BlockHash      common.Hash
		Block          *types.Block `rlp:"nil"`
		Height         uint64
		UsedViewNumber uint64
		Signature      []byte
	}

	if err := stream.Decode(&dec); err != nil {
		return err
	}

	// Проверка хэша
	if dec.Block != nil && dec.Block.Hash() != dec.BlockHash {
		return fmt.Errorf("block hash mismatch")
	}

	rs.QC = &dec.QC
	rs.BlockHash = dec.BlockHash
	rs.Height = dec.Height
	rs.UsedViewNumber = dec.UsedViewNumber
	rs.Signature = dec.Signature

	if dec.Block != nil {
		rs.Proposal = dec.Block
	} else {
		rs.Proposal = nil
	}

	return nil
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
