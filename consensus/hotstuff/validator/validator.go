package validator

import (
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
)

// New возвращает валидатора с указанным адресом
func New(addr crypto.PublicKey) Validator {
	return &defaultValidator{
		address: addr,
	}
}

// NewSet возвращает множество валидаторов из заданных адресов
func NewSet(addrs []crypto.PublicKey, policy *ProposerPolicy) ValidatorSet {
	return newDefaultSet(addrs, policy)
}
