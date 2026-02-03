package backend

import (
	"bytes"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	istanbulcommon "github.com/ethereum/go-ethereum/consensus/istanbul/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rpc"
)

func (sb *HotStuffBackend) Author(header *types.Header) (common.Address, error) {
	//TODO implement me
	panic("implement me")
}

// VerifyHeader выполняет проверку блока по правилам консенсуса
func (sb *HotStuffBackend) VerifyHeader(chain consensus.ChainHeaderReader, header *types.Header, seal bool) error {
	if header.Number == nil {
		return hotcommon.ErrUnknownBlock
	}

	// проверяем то что временная метка блока укладывается во временное окно
	adjustedTimeNow := time.Now().Add(time.Duration(sb.config.AllowedFutureBlockTime) * time.Second).Unix()
	if header.Time > uint64(adjustedTimeNow) {
		return consensus.ErrFutureBlock
	}

	// проверка того что поле nonce блока заполнена заглушкой
	if header.Nonce != (hotcommon.EmptyBlockNonce) && !bytes.Equal(header.Nonce[:], nonceAuthVote) && !bytes.Equal(header.Nonce[:], nonceDropVote) {
		return istanbulcommon.ErrInvalidNonce
	}

	// проверка метки консенсуса (поле MixDigest не нужен в консенсуса поэтому используем для хренения метки)
	if header.MixDigest != hotcommon.HotStuffDigest {
		return hotcommon.ErrInvalidMixDigest
	}

	// проверка того что поле uncles блока заполнена заглушкой
	if header.UncleHash != nilUncleHash {
		return hotcommon.ErrInvalidUncleHash
	}

	// проверка того что поле текущей сложности блока заполнена заглушкой
	if header.Difficulty == nil || header.Difficulty.Cmp(hotcommon.DefaultDifficulty) != 0 {
		return hotcommon.ErrInvalidDifficulty
	}

	return nil
}

func (sb *HotStuffBackend) VerifyHeaders(chain consensus.ChainHeaderReader, headers []*types.Header, seals []bool) (chan<- struct{}, <-chan error) {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) VerifyUncles(chain consensus.ChainReader, block *types.Block) error {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) Prepare(chain consensus.ChainHeaderReader, header *types.Header) error {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) Finalize(chain consensus.ChainHeaderReader, header *types.Header, state *state.StateDB, txs []*types.Transaction, uncles []*types.Header) {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) FinalizeAndAssemble(chain consensus.ChainHeaderReader, header *types.Header, state *state.StateDB, txs []*types.Transaction, uncles []*types.Header, receipts []*types.Receipt) (*types.Block, error) {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) Seal(chain consensus.ChainHeaderReader, block *types.Block, results chan<- *types.Block, stop <-chan struct{}) error {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) SealHash(header *types.Header) common.Hash {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) CalcDifficulty(chain consensus.ChainHeaderReader, time uint64, parent *types.Header) *big.Int {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) APIs(chain consensus.ChainHeaderReader) []rpc.API {
	//TODO implement me
	panic("implement me")
}

func (sb *HotStuffBackend) Close() error {
	//TODO implement me
	panic("implement me")
}
