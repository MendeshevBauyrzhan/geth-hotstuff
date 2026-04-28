package pacemaker

import (
	"context"

	hotcommon "github.com/ethereum/go-ethereum/consensus/mhotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/db"
	"github.com/ethereum/go-ethereum/core/types"
)

// Start starts the Pacemaker.
func (hp *HotStuffPacemaker) Start() error {
	// subscribe
	hp.msgevent = hp.HotStuffEventMux.Subscribe([]byte{})

	// phase slots
	hp.setCommitSlot(hp.QCStorage.GetPhaseSlot(db.CommitViewKey))
	hp.setPrepareSlot(hp.QCStorage.GetPhaseSlot(db.PrepareViewKey))
	hp.setPrecommitSlot(hp.QCStorage.GetPhaseSlot(db.PrecommitViewKey))
	hp.setCurrentView(hp.prepareSlot.UsedViewNumber)

	// check that the block specified in commitSlot was inserted into the blockchain
	// (recovery after an emergency shutdown)
	lastProposal := hp.LastProposal()
	// if the block does not match in height or hash
	if lastProposal.Number().Uint64() != hp.commitSlot.Height || lastProposal.Hash() != hp.commitSlot.BlockHash {
		return hotcommon.ErrInvalidChain
	}

	// obtain a copy of StateDB for fast verification of double spends and transaction validity
	lastBlock := lastProposal.(*types.Block)
	precommitBlock := hp.BlockChain.GetBlockByNumber(hp.precommitSlot.Height)
	prepareBlock := hp.BlockChain.GetBlockByNumber(hp.prepareSlot.Height)
	// last state
	lastState, _, _ := hp.BlockChain.StateAt(lastBlock.Root())
	// state at PRE-COMMIT
	hp.precommitState = hp.ExecuteBlock(lastState, precommitBlock)
	// state at PREPARE
	hp.prepareState = hp.ExecuteBlock(hp.precommitState, prepareBlock)

	// set QCStorage cursor
	hp.setReadState(hp.prepareSlot.UsedViewNumber, false)

	hp.wg.Add(2)
	// create context, add tasks to wait group
	hp.pacemakerCtx, hp.pacemakerCancel = context.WithCancel(context.Background())

	// start event handler
	go func() {
		defer hp.wg.Done()
		hp.handleEvents()
	}()

	// start state machine loop
	go func() {
		defer hp.wg.Done()
		hp.loop()
	}()

	hp.Logger.Info("Started HotStuffPacemaker successfully!")

	return nil
}

// Stop stops the Pacemaker.
func (hp *HotStuffPacemaker) Stop() error {
	// unsubscribe from events
	hp.pacemakerCancel()
	hp.wg.Wait()
	hp.msgevent.Unsubscribe()

	err := hp.QCStorage.Close()
	if err != nil {
		hp.Logger.Warn("Cannot close QC storage", err)
		return err
	}

	hp.Logger.Info("HotStuffPacemaker stopped!")

	return nil
}
