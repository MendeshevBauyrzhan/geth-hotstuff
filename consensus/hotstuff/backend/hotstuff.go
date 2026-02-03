package backend

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/core"
	"github.com/ethereum/go-ethereum/consensus/istanbul"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethdb"
)

// Start начинает работу протокола (chain, currentBlock, hasBadBlock передается клиентом)
func (sb *HotStuffBackend) Start(chain consensus.ChainHeaderReader, currentBlock func() *types.Block, hasBadBlock func(db ethdb.Reader, hash common.Hash) bool) error {
	sb.pacemakerMu.Lock()
	defer sb.pacemakerMu.Unlock()
	// если pacemaker уже запущен
	if sb.pacemakerStarted {
		return hotcommon.ErrStartedEngine
	}

	// очистка предыдущего состояния
	sb.proposedBlockHash = common.Hash{}
	if sb.commitCh != nil {
		close(sb.commitCh)
	}
	sb.commitCh = make(chan *types.Block, 1)

	sb.chain = chain
	sb.currentBlock = currentBlock
	sb.hasBadBlock = hasBadBlock

	// запуск Pacemaker
	sb.pacemaker = core.New(sb, sb.config)
	if err := sb.pacemaker.Start(); err != nil {
		return err
	}

	sb.pacemakerStarted = true

	return nil
}

// Stop останавливает работу протокола
func (sb *HotStuffBackend) Stop() error {
	sb.pacemakerMu.Lock()
	defer sb.pacemakerMu.Unlock()

	if !sb.pacemakerStarted {
		return istanbul.ErrStoppedEngine
	}
	if err := sb.pacemaker.Stop(); err != nil {
		return err
	}
	sb.pacemakerStarted = false

	return nil
}
