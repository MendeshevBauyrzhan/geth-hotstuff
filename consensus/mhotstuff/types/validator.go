package types

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
)

// Validator describes the validator structure. A validator contains a BLS key.
type Validator struct {
	crypto.PublicKey
}

// ValidatorList describes the list of validators.
type ValidatorList struct {
	// IndexToVal mapping of list indices to validators.
	IndexToVal map[uint64]Validator
	// ValToAddress mapping of validators to Ethereum addresses.
	ValToAddress map[Validator]common.Address
}

// NewValidatorSet returns a new validator list.
func NewValidatorSet() *ValidatorList {
	return &ValidatorList{
		IndexToVal:   make(map[uint64]Validator),
		ValToAddress: make(map[Validator]common.Address),
	}
}

// GetByIndex returns a validator by index.
func (vals *ValidatorList) GetByIndex(i uint64) *Validator {
	if val, ok := vals.IndexToVal[i]; ok {
		return &val
	}
	return nil
}

// CalcProposer calculates the leader of the round using Round-Robin.
func (vals *ValidatorList) CalcProposer(round uint64) uint64 {
	n := len(vals.IndexToVal)
	// if the validator list is empty
	if n == 0 {
		return 0
	}
	return round % uint64(n)
}
