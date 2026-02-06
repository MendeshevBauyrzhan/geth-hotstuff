package types

import (
	"io"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
)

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

// View включает номер раунда и высоту цепочки которая ей соответствует.
// (в тексте дипломной работы объяснено что эти значения могут быть не равны).
type View struct {
	Round    uint64
	Sequence uint64
}

func (v *View) EncodeRLP(w io.Writer) error {
	return rlp.Encode(w, []interface{}{v.Round, v.Sequence})
}

func (v *View) DecodeRLP(s *rlp.Stream) error {
	var view struct {
		Round    uint64
		Sequence uint64
	}

	if err := s.Decode(&view); err != nil {
		return err
	}
	v.Round, v.Sequence = view.Round, view.Sequence
	return nil
}
