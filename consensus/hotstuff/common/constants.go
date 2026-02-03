package common

import (
	"crypto/sha256"
	"math/big"

	"github.com/ethereum/go-ethereum/core/types"
)

var (
	HotStuffDigest = sha256.Sum256([]byte("HotStuff"))
	// заглушка для поля целевой сложности PoW блока (необходима для совместимости с EVM)
	DefaultDifficulty = big.NewInt(1)
	// заглушка для хэша на блок "дядю" (для совместимости с EVM)
	NilUncleHash = types.CalcUncleHash(nil)
	// заглушка для nonce блока PoW (для совместимости с EVM)
	EmptyBlockNonce = types.BlockNonce{}
)
