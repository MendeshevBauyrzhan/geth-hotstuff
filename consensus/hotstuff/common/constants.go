package common

import (
	"math/big"

	"github.com/ethereum/go-ethereum/core/types"
)

var (
	// заглушка для поля целевой сложности PoW блока (необходима для совместимости с EVM)
	DefaultDifficulty = big.NewInt(1)
	// заглушка для хэша на блок "дядю" (для совместимости с EVM)
	NilUncleHash = types.CalcUncleHash(nil)
	// заглушка для nonce блока PoW (для совместимости с EVM)
	EmptyBlockNonce = types.BlockNonce{}
)
