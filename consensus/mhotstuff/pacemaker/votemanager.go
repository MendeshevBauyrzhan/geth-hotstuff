package pacemaker

import (
	"context"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
	"github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/rlp"
)

// VoteSlot voting slot for a single round.
type VoteSlot struct {
	// different QC builders for different blocks in the same view
	votes map[types.Vote]*QCBuilder
	// validators who have voted
	voted  map[uint64]struct{}
	lotMu  sync.Mutex
	timer  <-chan time.Time
	ctx    context.Context
	cancel context.CancelFunc
}

// computeLiederTimeout() implements leader timeout calculation.
func (hp *HotStuffPacemaker) computeLiederTimeout() time.Duration {
	// base timeout = minimum + increment per validator * number of validators
	base := hp.MinTimeout + time.Duration(len(hp.Validators.IndexToVal))*hp.DeltaTimeout
	// exponential increase depending on the number of consecutive timeouts
	base = base * (1 << hp.timeoutLiederCount.Load())
	// the number of timeouts cannot exceed 30
	// otherwise uint64 overflow would occur
	if hp.timeoutLiederCount.Load() > 30 {
		hp.timeoutLiederCount.Store(30)
	}
	// check for exceeding the maximum timeout
	if base > hp.MaxTimeout {
		base = hp.MaxTimeout
	}
	return base
}

// getSlotPointer returns the voting slot for the view
func (hp *HotStuffPacemaker) getSlotPointer(view uint64) (*VoteSlot, bool) {
	hp.vmMu.RLock()
	defer hp.vmMu.RUnlock()
	lot, ok := hp.vm[view]
	return lot, ok
}

// setSlotPointer sets the voting slot for the view
func (hp *HotStuffPacemaker) setSlotPointer(view uint64, lot *VoteSlot) {
	hp.vmMu.Lock()
	defer hp.vmMu.Unlock()
	hp.vm[view] = lot
}

// getSlot returns the slot values
func (vl *VoteSlot) getSlot() VoteSlot {
	vl.lotMu.Lock()
	defer vl.lotMu.Unlock()
	return *vl
}

// waiter function waiting for votes for a specific view.
func (hp *HotStuffPacemaker) waiter(view uint64, lot *VoteSlot) {
	// get slot value
	lotValue := lot.getSlot()
	// wait either for timeout or quorum collection
	select {
	case <-lotValue.timer:
		hp.timeoutLiederCount.Add(1)
	case <-lotValue.ctx.Done():
		hp.timeoutLiederCount.Store(0)
	}
	// clean up nil slots
	hp.vmMu.Lock()
	defer hp.vmMu.Unlock()

	// delete nil slots
	for i, v := range hp.vm {
		if v == nil {
			delete(hp.vm, i)
		}
	}
	// set own slot to nil
	hp.vm[view] = nil
}

// ProcessVote processes a single vote.
func (hp *HotStuffPacemaker) ProcessVote(msg *types.Message) {
	// extract vote
	vote, ok := msg.Content.(*types.Vote)
	if !ok {
		return
	}

	if vote.BlockHash != hp.GenesisHash || vote.PreviousViewNumber != 0 {
		// verify aggregate
		verify, err := hp.VerifyQC(msg.QC)
		if err != nil && !verify {
			hp.Logger.Warn("QC verification error", "err", err)
			return
		}
	}

	// check that we are the leader for the round specified in the message
	if hp.Validators.CalcProposer(msg.UsedViewNumber) != hp.Self {
		return
	}

	// get the slot for the vote view
	lot, ok := hp.getSlotPointer(msg.UsedViewNumber)
	// if the slot has not been created yet
	if !ok {
		// create slot and start waiter with context
		ctx, cancel := context.WithCancel(context.Background())
		lot = &VoteSlot{
			votes:  make(map[types.Vote]*QCBuilder),
			voted:  make(map[uint64]struct{}),
			timer:  time.After(hp.computeLiederTimeout()),
			ctx:    ctx,
			cancel: cancel,
		}
		hp.setSlotPointer(msg.UsedViewNumber, lot)
		go hp.waiter(msg.UsedViewNumber, lot)
	} else if lot == nil {
		return
	}

	// if this validator has voted in this view then, reject their vote
	if _, ok = lot.voted[msg.ValIndex]; ok {
		return
	}

	// align PREPARE
	if msg.QC.Expands(hp.getPrecommitSlot()) {
		if vote.PreviousViewNumber <= hp.getPrepareSlot().UsedViewNumber && vote.BlockHash != hp.getPrepareSlot().BlockHash {
			// we can send alignment
			prepareSlot := *hp.getPrepareSlot()
			if prepareSlot.Proposal == nil {
				prepareSlot.Proposal = hp.BlockChain.GetBlock(prepareSlot.BlockHash, prepareSlot.Height)
			}
			hp.sendProposal(&prepareSlot, msg.ValIndex)
			return
		}
	}
	// synchronization
	if next := hp.QCStorage.GetNextSlot(vote.PreviousViewNumber); next != nil {
		if next.QC.BlockHash == vote.BlockHash && next.QC.PreviousViewNumber == vote.PreviousViewNumber {
			next.Proposal = hp.BlockChain.GetBlock(next.BlockHash, next.Height)
			hp.sendProposal(next, msg.ValIndex)
			return
		}
	}

	// if the vote could not be used for PREPARE alignment or synchronization
	// then process it as a vote
	lot.lotMu.Lock()
	defer lot.lotMu.Unlock()
	qcb, ok := lot.votes[*vote]
	// if QCBuilder has not been created yet
	if !ok {
		// create QCBuilder
		qcb = NewQCBuilder(hp.Validators)
		lot.votes[*vote] = qcb
	}
	// add signature to the aggregate
	err := qcb.Add(msg)
	if err != nil {
		log.Warn("QC add error", "err", err)
		return
	}
	// mark that the validator has already voted
	lot.voted[msg.ValIndex] = struct{}{}
	// if quorum is collected
	if qcb.Count == 2*hp.F()+1 {
		// form QC
		aggregate := qcb.GetQuorum()
		aggregate.PreviousViewNumber = vote.PreviousViewNumber
		aggregate.BlockHash = vote.BlockHash
		// slot to send
		slotToSent := &types.RoundSlot{}
		slotToSent.QC = aggregate
		slotToSent.UsedViewNumber = msg.UsedViewNumber
		hp.sendProposal(slotToSent, msg.ValIndex)
		// interrupt waiting if quorum was collected
		lot.cancel()
		return
	}
}

// sendProposal sends a ProposeBlock message
func (hp *HotStuffPacemaker) sendProposal(rs *types.RoundSlot, valIndex uint64) {
	// if an empty slot is passed, exit
	if rs.QC == nil {
		return
	}
	// whether broadcasting is needed
	isNeedBroadCast := false
	// if the slot's block is empty
	if rs.Proposal == nil {
		// create block
		var err error
		rs.Proposal, err = hp.BuildProposal(rs.QC.BlockHash, new(big.Int).SetUint64(hp.getPrepareSlot().Height+1))
		if err != nil {
			log.Warn("Build proposal error", "err", err)
			return
		}
		isNeedBroadCast = true
	}
	msg := &types.Message{
		Dom:            crypto.DomainPropose,
		Content:        &types.ProposeBlock{Proposal: rs.Proposal},
		UsedViewNumber: rs.UsedViewNumber,
		QC:             rs.QC,
		ValIndex:       hp.Validators.CalcProposer(rs.UsedViewNumber),
	}
	// if the signature field is empty
	if rs.Signature == nil {
		sig, err := hp.bls.Sign(msg, hp.SecretKey)
		if err != nil {
			hp.Logger.Warn("Sign error", "err", err)
			return
		}
		sigBytes, _ := sig.Compress()
		msg.Signature = make([]byte, len(sigBytes))
		copy(msg.Signature, sigBytes)
	}
	// encode message
	payload, _ := rlp.EncodeToBytes(msg)
	// broadcast if necessary
	if isNeedBroadCast {
		hp.Broadcast(hp.Validators, payload)
		return
	}
	// send to specific node
	val := hp.Validators.IndexToVal[valIndex]
	hp.SendPeer(&val, payload)
	// logging
}
