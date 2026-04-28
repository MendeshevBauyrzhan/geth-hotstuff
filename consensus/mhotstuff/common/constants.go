package common

import (
	"crypto/sha256"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

var (
	// placeholder for the block's MixDigest field
	HotStuffDigest = sha256.Sum256([]byte("HotStuff"))
	// placeholder for the block's current difficulty field
	DefaultDifficulty = big.NewInt(1)
	// placeholder for the block's uncle hash
	NilUncleHash = types.CalcUncleHash(nil)
	// placeholder for the block's nonce field
	EmptyBlockNonce = types.BlockNonce{}
	// hash of empty input
	EmptyInputHash = common.HexToHash("0xc5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470")
)

const (
	// message code for the HotStuff protocol
	HotStuffMsgCode = 0x00
)
