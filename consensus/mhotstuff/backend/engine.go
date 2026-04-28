package backend

import (
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	hotcommon "github.com/ethereum/go-ethereum/consensus/mhotstuff/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/ethereum/go-ethereum/trie"
)

// The methods below are not required for the HotStuff protocol to function.
// They are implemented solely to satisfy the Geth Engine interface.
// Implementations are safe no-ops.

func (sb *HotStuffBackend) Author(header *types.Header) (common.Address, error) {
	return common.Address{}, nil
}

func (sb *HotStuffBackend) VerifyHeader(chain consensus.ChainHeaderReader, header *types.Header, seal bool) error {
	return nil
}

func (sb *HotStuffBackend) VerifyHeaders(chain consensus.ChainHeaderReader, headers []*types.Header, seals []bool) (chan<- struct{}, <-chan error) {
	results := make(chan error, len(headers))
	for range headers {
		results <- nil
	}
	return make(chan struct{}), results
}

func (sb *HotStuffBackend) VerifyUncles(chain consensus.ChainReader, block *types.Block) error {
	return nil
}

func (sb *HotStuffBackend) Prepare(chain consensus.ChainHeaderReader, header *types.Header) error {
	return nil
}

func (sb *HotStuffBackend) Finalize(chain consensus.ChainHeaderReader, header *types.Header, state *state.StateDB, txs []*types.Transaction, uncles []*types.Header) {

}

func (sb *HotStuffBackend) FinalizeAndAssemble(chain consensus.ChainHeaderReader, header *types.Header, state *state.StateDB, txs []*types.Transaction, uncles []*types.Header, receipts []*types.Receipt) (*types.Block, error) {
	return types.NewBlock(header, txs, nil, receipts, new(trie.Trie)), nil
}

func (sb *HotStuffBackend) Seal(chain consensus.ChainHeaderReader, block *types.Block, results chan<- *types.Block, stop <-chan struct{}) error {
	select {
	case results <- block:
	case <-stop:
	}
	return nil
}

func (sb *HotStuffBackend) SealHash(header *types.Header) common.Hash {
	return header.Hash()
}

func (sb *HotStuffBackend) CalcDifficulty(chain consensus.ChainHeaderReader, time uint64, parent *types.Header) *big.Int {
	return hotcommon.DefaultDifficulty
}

func (sb *HotStuffBackend) APIs(chain consensus.ChainHeaderReader) []rpc.API {
	return nil
}

func (sb *HotStuffBackend) Protocol() consensus.Protocol {
	return consensus.HotStuffProtocol
}

func (sb *HotStuffBackend) Close() error {
	return nil
}
