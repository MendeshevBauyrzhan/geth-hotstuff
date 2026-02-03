package types

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
)

// Validator описывает валидатора
type Validator struct {
	PublicKey crypto.PublicKey
	Address   common.Address
}

type Validators []Validator

// String преобразует в строку адрес валидатора.
func (val Validator) String() string {
	return val.PublicKey.String() + "|" + val.Address.String()
}

// NewValidator возвращает валидатора с указанным адресом и публичным ключом
func NewValidator(pk crypto.PublicKey, addr common.Address) Validator {
	return Validator{
		PublicKey: pk,
		Address:   addr,
	}
}

// Size возвращает количество валидаторов в множестве
func (valSet Validators) Size() uint64 {
	return uint64(len(valSet))
}

// GetByIndex получение валидатора по индексу
func (valSet Validators) GetByIndex(i uint64) Validator {
	if i < valSet.Size() {
		return valSet[i]
	}
	return Validator{}
}

func (valSet Validators) In(v *Validator) (uint64, bool) {
	var i uint64 = 0
	for _, val := range valSet {
		if val == *v {
			return i, true
		}
		i++
	}
	return 0, false
}

// CalcProposer вычисляет валидатора нового раунда
func (valSet Validators) CalcProposer(round uint64) Validator {
	n := valSet.Size()
	if n == 0 {
		return Validator{}
	}
	return valSet[round%n]
}
