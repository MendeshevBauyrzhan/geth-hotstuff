package types

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
)

type Validator struct {
	crypto.PublicKey
}

type ValidatorSet struct {
	IndexToVal   map[uint64]Validator
	valToAddress map[Validator]common.Address
}

func NewValidatorSet() *ValidatorSet {
	return &ValidatorSet{
		IndexToVal:   make(map[uint64]Validator),
		valToAddress: make(map[Validator]common.Address),
	}
}

// GetByIndex получение валидатора по индексу
func (vals *ValidatorSet) GetByIndex(i uint64) *Validator {
	if val, ok := vals.IndexToVal[i]; ok {
		return &val
	}
	return nil
}

// CalcProposer вычисляет валидатора нового раунда
func (vals *ValidatorSet) CalcProposer(round uint64) uint64 {
	n := len(vals.IndexToVal)
	if n == 0 {
		return -1
	}
	return round % uint64(n)
}
