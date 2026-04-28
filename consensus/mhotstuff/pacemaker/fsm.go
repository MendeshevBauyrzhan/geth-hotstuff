package pacemaker

import (
	"time"

	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/db"
	hottypes "github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/rlp"
	blst "github.com/supranational/blst/bindings/go"
)

// handleEvents processes a received message event.
func (hp *HotStuffPacemaker) handleEvents() {
	for {
		select {
		case <-hp.pacemakerCtx.Done():
			return
		case event, ok := <-hp.msgevent.Chan():
			if !ok {
				return
			}
			// call handler
			go hp.handleMsg(event.Data.([]byte))
		}
	}
}

// loop is the main loop of the Pacemaker.
func (hp *HotStuffPacemaker) loop() {
	for {
		select {
		case <-hp.pacemakerCtx.Done():
			return
		default:
			// get the next slot from PREPARE
			var slot *hottypes.RoundSlot
			lastView, isProgress := hp.getReadState()
			if isProgress {
				slot, _ = hp.QCStorage.GetSlot(lastView)
			} else {
				slot = hp.QCStorage.GetNextSlot(lastView)
			}

			// if slot exists
			if slot != nil {
				hp.setReadState(slot.UsedViewNumber, false)
				// if the slot extends PRE-COMMIT
				if slot.QC.Expands(hp.prepareSlot) {
					hp.onPrepareExpansion(slot)
				} else if slot.QC.Expands(hp.precommitSlot) {
					hp.onPrecommitExpansion(slot)
				}
			}
			hp.setCurrentView(hp.currentView + 1)
			// vote for the next view
			err := hp.sendVote(hp.currentView, hp.prepareSlot)
			if err != nil {
				hp.Logger.Warn("Failed to sent vote", "err", err)
			}
			// increment current view
			// start the timer and wait for progress
			hp.timeChan = time.After(hp.computeTimeout())
			select {
			case <-hp.timeChan:
				// increment timeout counter
				hp.timeoutCount++
				break
			case <-hp.roundCh:
				// reset timeout counter
				hp.timeoutCount = 0
				break
			}
		}
	}
}

// TryProgressState applies the block to the state. If the block cannot be applied, the slot is removed from the DB.
func (hp *HotStuffPacemaker) TryProgressState(state *state.StateDB, rs *hottypes.RoundSlot) (*state.StateDB, error) {
	// apply the block
	newState := hp.ExecuteBlock(state, rs.Proposal.(*types.Block))
	// if application fails (double spends, invalid transactions)
	if newState == nil {
		err := hp.QCStorage.Remove(rs.UsedViewNumber)
		hp.Logger.Info("Double spend or invalid Tx", "block", rs.Proposal.Hash())
		return nil, err
	}
	// return the new state
	return newState, nil
}

// onPrecommitExpansion is called when receiving a slot that extends PRE-COMMIT
func (hp *HotStuffPacemaker) onPrecommitExpansion(rs *hottypes.RoundSlot) error {
	// check block height
	if rs.Height != hp.precommitSlot.Height+1 {
		// delete the slot
		if err := hp.QCStorage.Remove(rs.UsedViewNumber); err != nil {
			panic(err)
		}
		return nil
	}
	// verify the block
	newState, err := hp.TryProgressState(hp.precommitState, rs)
	if err != nil {
		return err
	}
	// delete the old PREPARE
	if err = hp.QCStorage.Remove(hp.prepareSlot.UsedViewNumber); err != nil {
		panic(err)
	}
	// slot becomes the new PREPARE
	if err = hp.QCStorage.SetPhase(db.PrepareViewKey, rs.UsedViewNumber); err != nil {
		panic("Set phase error! DB has been corrupted!")
	}
	hp.precommitState = newState
	hp.setPrepareSlot(rs)
	log.Info("New PREPARE", "block", rs.Proposal.Hash())
	return nil
}

// onPrepareExpansion is called when receiving a slot that extends PREPARE
func (hp *HotStuffPacemaker) onPrepareExpansion(rs *hottypes.RoundSlot) error {
	// check block height
	if rs.Height != hp.prepareSlot.Height+1 {
		// delete the slot
		if err := hp.QCStorage.Remove(rs.UsedViewNumber); err != nil {
			panic(err)
		}
		return nil
	}
	// verify the block
	newState, err := hp.TryProgressState(hp.prepareState, rs)
	if err != nil {
		return err
	}

	// delete all extra slots between PREPARE and rs
	if err = hp.QCStorage.RemoveBetween(hp.prepareSlot.UsedViewNumber, rs.UsedViewNumber); err != nil {
		hp.Logger.Warn("Cannot remove between elements", hp.prepareSlot.UsedViewNumber)
		return err
	}

	// for genesis block which does not require commit
	if hp.prepareSlot.Proposal != nil {
		// commit the block
		err = hp.Commit(hp.prepareSlot.Proposal.(*types.Block))
		if err != nil {
			panic("Insertion Error! DB has been corrupted!")
		}

		// update the slot after insertion
		hp.prepareSlot.Proposal = nil
		if err = hp.QCStorage.UpdateSlot(hp.precommitSlot); err != nil {
			panic("Update Error! DB has been corrupted!")
		}
	}

	// rotate phases
	if err = hp.QCStorage.PhaseShift(rs.UsedViewNumber); err != nil {
		panic("Phase Shift Error! DB has been corrupted!")
	}
	hp.precommitState = hp.prepareState
	hp.prepareState = newState

	oldPrepare := hp.prepareSlot
	oldPreCommit := hp.precommitSlot
	hp.setPrepareSlot(rs)
	hp.setPrecommitSlot(oldPrepare)
	hp.setCommitSlot(oldPreCommit)

	hp.setCurrentView(hp.precommitSlot.UsedViewNumber)

	log.Info("Phase shifting", rs.Proposal.Hash().Hex())

	return nil
}

// handleMsg processes a received message.
func (hp *HotStuffPacemaker) handleMsg(payload []byte) {
	// decode message
	msg := new(hottypes.Message)
	msg.QC = hottypes.NewQC(hp.F())
	if err := rlp.DecodeBytes(payload, msg); err != nil {
		hp.Logger.Warn("Failed to decode message", "err", err)
		return
	}
	// check if the validator exists in the validator list
	if hp.Validators.GetByIndex(msg.ValIndex) == nil {
		hp.Logger.Warn("Unknown validator", "index", msg.ValIndex)
		return
	}

	// verify signature
	sig := &crypto.P2Affine{new(blst.P2Affine)}
	sig.Uncompress(msg.Signature)
	verify, err := hp.bls.Verify(msg, sig, &hp.Validators.GetByIndex(msg.ValIndex).PublicKey)
	if err != nil || !verify {
		hp.Logger.Warn("Invalid signature", "err", err)
		return
	}

	// perform actions according to message type
	switch msg.Dom {
	// for ProposeBlock message
	case crypto.DomainPropose:
		// verify aggregate
		verify, err = hp.VerifyQC(msg.QC)
		if err != nil || !verify {
			hp.Logger.Warn("QC verification error", "err", err)
			return
		}
		// if the sender is not the leader of the round
		if hp.Validators.CalcProposer(msg.UsedViewNumber) != msg.ValIndex {
			log.Warn("Not leader!")
			return
		}
		// extract block from message
		proposeBlock, ok := msg.Content.(*hottypes.ProposeBlock)
		if !ok {
			log.Warn("Cannot cast to proposal!")
			return
		}
		proposal := proposeBlock.Proposal
		// block hash
		hash := proposal.Hash()
		// verify the block
		if err = hp.Verify(proposal); err != nil {
			log.Warn("Verify block error!", "err", err)
			return
		}
		// verify that b.justify.node == b.parent (One-Chain rule)
		if (proposal).(*types.Block).ParentHash() != msg.QC.BlockHash {
			log.Warn("One chain not correct!", "err", err)
			return
		}
		slot := &hottypes.RoundSlot{
			QC:             msg.QC,
			BlockHash:      hash,
			Proposal:       proposal,
			UsedViewNumber: msg.UsedViewNumber,
			Signature:      msg.Signature,
			Height:         proposal.Number().Uint64(),
		}
		// if the received slot is below PREPARE
		if slot.UsedViewNumber <= hp.getPrepareSlot().UsedViewNumber {
			return
		}
		// save the slot
		if err = hp.QCStorage.SaveSlot(slot); err != nil {
			return
		}
		// if the slot creates progress (extends PREPARE or PRE-COMMIT)
		if slot.QC.Expands(hp.getPrecommitSlot()) || slot.QC.Expands(hp.getPrepareSlot()) {
			hp.setReadState(slot.UsedViewNumber, true)
			// send interrupt
			select {
			case hp.roundCh <- struct{}{}:
			default:
			}
		}
	case crypto.DomainVote:
		// if message type is Vote, process the vote
		hp.ProcessVote(msg)
	}
}
