package pacemaker

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/consensus/mhotstuff/backend"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	hottypes "github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/event"
	"github.com/ethereum/go-ethereum/rlp"
	blst "github.com/supranational/blst/bindings/go"
)

// HotStuffPacemaker implements Pacemaker.
type HotStuffPacemaker struct {
	// backend
	*backend.HotStuffBackend
	// subscription handle for consensus message events
	msgevent *event.TypeMuxSubscription

	// round number
	currentView uint64
	// round number where the RoundSlot that creates progress is located
	lastView   uint64
	isProgress bool
	mu         sync.Mutex

	// PREPARE, PRE-COMMIT, COMMIT slots
	commitSlot    *hottypes.RoundSlot
	prepareSlot   *hottypes.RoundSlot
	precommitSlot *hottypes.RoundSlot
	commitMu      sync.RWMutex
	precommitMu   sync.RWMutex
	prepareMU     sync.RWMutex

	// state copies for fast verification of double spends
	// and transaction validity
	precommitState *state.StateDB
	prepareState   *state.StateDB

	// channels for validator and leader timeout
	roundCh chan struct{}
	// BLS signing and aggregation scheme methods
	bls crypto.BLS

	// Pacemaker context
	pacemakerCtx context.Context
	// context cancel function
	pacemakerCancel context.CancelFunc
	// wait group
	wg sync.WaitGroup

	// number of consecutive timeouts that have occurred
	timeoutCount uint64
	// timer
	timeChan <-chan time.Time

	// mapping of round numbers to votes for that round
	vm   map[uint64]*VoteSlot
	vmMu sync.RWMutex
	// leader timeouts
	timeoutLiederCount atomic.Uint64
}

func (hp *HotStuffPacemaker) setReadState(lastView uint64, isProgress bool) {
	hp.mu.Lock()
	defer hp.mu.Unlock()
	hp.lastView = lastView
	hp.isProgress = isProgress
}

func (hp *HotStuffPacemaker) getReadState() (uint64, bool) {
	hp.mu.Lock()
	defer hp.mu.Unlock()
	return hp.lastView, hp.isProgress
}

func (hp *HotStuffPacemaker) setCurrentView(newValue uint64) {
	hp.currentView = newValue
}

func (hp *HotStuffPacemaker) getCommitSlot() *hottypes.RoundSlot {
	hp.commitMu.RLock()
	defer hp.commitMu.RUnlock()
	return hp.commitSlot
}

func (hp *HotStuffPacemaker) setCommitSlot(rs *hottypes.RoundSlot) {
	hp.commitMu.Lock()
	defer hp.commitMu.Unlock()
	hp.commitSlot = rs
}

func (hp *HotStuffPacemaker) getPrepareSlot() *hottypes.RoundSlot {
	hp.prepareMU.RLock()
	defer hp.prepareMU.RUnlock()
	return hp.prepareSlot
}

func (hp *HotStuffPacemaker) setPrepareSlot(rs *hottypes.RoundSlot) {
	hp.prepareMU.Lock()
	defer hp.prepareMU.Unlock()
	hp.prepareSlot = rs
}

func (hp *HotStuffPacemaker) getPrecommitSlot() *hottypes.RoundSlot {
	hp.precommitMu.RLock()
	defer hp.precommitMu.RUnlock()
	return hp.precommitSlot
}

func (hp *HotStuffPacemaker) setPrecommitSlot(rs *hottypes.RoundSlot) {
	hp.precommitMu.Lock()
	defer hp.precommitMu.Unlock()
	hp.precommitSlot = rs
}

// NewHotStuffPacemaker creates a new HotStuffPacemaker.
func NewHotStuffPacemaker(bc *backend.HotStuffBackend) *HotStuffPacemaker {
	return &HotStuffPacemaker{
		HotStuffBackend: bc,
		roundCh:         make(chan struct{}),
		vm:              make(map[uint64]*VoteSlot),
	}
}

// computeTimeout calculates the timeout for the current round.
func (hp *HotStuffPacemaker) computeTimeout() time.Duration {
	// base timeout = minimum + increment per validator * number of validators
	base := hp.MinTimeout + time.Duration(len(hp.Validators.IndexToVal))*hp.DeltaTimeout
	// exponential increase depending on the number of consecutive timeouts
	base = base * (1 << hp.timeoutCount)
	// the number of timeouts cannot exceed 30
	// otherwise uint64 overflow would occur
	if hp.timeoutCount > 30 {
		hp.timeoutCount = 30
	}
	// check for exceeding the maximum timeout
	if base > hp.MaxTimeout {
		base = hp.MaxTimeout
	}
	return base
}

// sendVote sends a vote for the block to the leader.
func (hp *HotStuffPacemaker) sendVote(viewNumber uint64, rs *hottypes.RoundSlot) error {
	// do not send a vote to ourselves
	leaderIndex := hp.Validators.CalcProposer(viewNumber)
	if leaderIndex == hp.Self {
		return nil
	}
	// initialize message
	msg := &hottypes.Message{
		// message type - vote
		Dom: crypto.DomainVote,
		// vote for the slot in PREPARE
		Content:        &hottypes.Vote{BlockHash: rs.BlockHash, PreviousViewNumber: rs.UsedViewNumber},
		UsedViewNumber: viewNumber,
		QC:             rs.QC,
		ValIndex:       hp.Self,
	}
	// sign the message
	sig, err := hp.bls.Sign(msg, hp.SecretKey)
	if err != nil {
		hp.Logger.Warn("Cannot sign vote", "err", err)
		return err
	}
	// save compressed signature representation
	sigBytes, _ := sig.Compress()
	msg.Signature = make([]byte, len(sigBytes))
	copy(msg.Signature, sigBytes)
	data, err := rlp.EncodeToBytes(msg)
	if err != nil {
		hp.Logger.Warn("Cannot encode vote", "err", err)
	}
	// send to leader
	if err = hp.SendPeer(hp.Validators.GetByIndex(leaderIndex), data); err != nil {
		return err
	}
	return nil
}

// VerifyQC verifies the QC.
func (hp *HotStuffPacemaker) VerifyQC(qc *hottypes.QC) (bool, error) {
	// filter duplicate validators
	signers := make(map[uint64]struct{})
	for _, v := range qc.ValIndexes {
		signers[v] = struct{}{}
	}
	// exit if the number of signatures is not equal to the quorum
	if uint64(len(signers)) != 2*hp.F()+1 {
		return false, fmt.Errorf("not enough signers %d", len(signers))
	}
	// check for the presence of the specified validators in the list
	// and build the list of public keys
	publicKeys := make([]crypto.Key, 0, 2*hp.F()+1)
	for _, v := range qc.ValIndexes {
		pk := hp.Validators.GetByIndex(v)
		if pk == nil {
			return false, nil
		}
		publicKeys = append(publicKeys, crypto.Key(&pk.PublicKey))
	}
	// extract signature from compressed representation
	var sig crypto.P2Affine
	sig.Signature = new(blst.P2Affine)
	err := sig.Uncompress(qc.Signature)
	if err != nil {
		return false, err
	}
	// verify
	verify, err := hp.bls.AggregateVerify(qc, &sig, publicKeys...)
	if err != nil {
		return false, err
	}
	return verify, nil
}
