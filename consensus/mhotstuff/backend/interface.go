package backend

import (
	"github.com/ethereum/go-ethereum/common"
	hottypes "github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
)

// Backend is the middleware between the Geth client and the Pacemaker.
// It provides the Pacemaker with methods to access Geth client resources.
type Backend interface {
	// Broadcast sends a message to all validators including itself.
	Broadcast(*hottypes.ValidatorList, []byte) error
	// Gossip sends a message to all validators except itself.
	Gossip(*hottypes.ValidatorList, []byte) error
	// SendPeer sends a message to the specified validator.
	SendPeer(*hottypes.Validator, []byte) error
	// Verify checks the block for validity.
	Verify(hottypes.Proposal) error
	// BuildProposal creates a new block. Transactions are taken from the Geth client's transaction pool.
	BuildProposal(common.Hash) (hottypes.Proposal, error)
	// Commit finalizes the block and inserts it into the blockchain.
	Commit(hottypes.Proposal, common.Hash, uint64) error
	// LastProposal returns the last block in the blockchain.
	LastProposal() hottypes.Proposal
	// F returns the maximum allowed number of Byzantine faults in the network.
	F() uint64
}

// Pacemaker is the protocol state machine. It is the Consensus Layer of the Geth client.
type Pacemaker interface {
	// Start starts the Pacemaker.
	Start() error
	// Stop stops the Pacemaker.
	Stop() error
}
