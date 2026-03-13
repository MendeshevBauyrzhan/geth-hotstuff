package types

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
)

// Validator описывает структуру валидатора. Валидатор содержит BLS ключ.
type Validator struct {
	crypto.PublicKey
}

// ValidatorList описывает список валидаторов.
type ValidatorList struct {
	// IndexToVal отображение индексов списка на валидаторов.
	IndexToVal map[uint64]Validator
	// ValToAddress отображение валидаторов на Ethereum адреса.
	ValToAddress map[Validator]common.Address
}

// NewValidatorSet возвращает новый список валидаторов.
func NewValidatorSet() *ValidatorList {
	return &ValidatorList{
		IndexToVal:   make(map[uint64]Validator),
		ValToAddress: make(map[Validator]common.Address),
	}
}

// GetByIndex возвращает валидатора по индексу.
func (vals *ValidatorList) GetByIndex(i uint64) *Validator {
	if val, ok := vals.IndexToVal[i]; ok {
		return &val
	}
	return nil
}

// CalcProposer вычисляет лидера раунда по Round-Robin.
func (vals *ValidatorList) CalcProposer(round uint64) uint64 {
	n := len(vals.IndexToVal)
	// если список валидаторов пуст
	if n == 0 {
		return -1
	}
	return round % uint64(n)
}
