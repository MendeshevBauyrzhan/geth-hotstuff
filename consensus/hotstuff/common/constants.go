package common

import (
	"crypto/sha256"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

var (
	// заглушка для поля MixDigest блока
	HotStuffDigest = sha256.Sum256([]byte("HotStuff"))
	// заглушка для поля текущей слонжности блока
	DefaultDifficulty = big.NewInt(1)
	// заглушка для хэша дядушек блока
	NilUncleHash = types.CalcUncleHash(nil)
	// заглушка для поля nonce блока
	EmptyBlockNonce = types.BlockNonce{}
	// хэш пустого ввода
	EmptyInputHash = common.HexToHash("0xc5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470")
	// минимальный газ блока
	MinGasLimit uint64 = 30000000
)

const (
	// код сообщения протокола HotStuff
	HotStuffMsgCode = 0x11
)
