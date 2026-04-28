package pacemaker

import (
	hotcommon "github.com/ethereum/go-ethereum/consensus/mhotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
	blst "github.com/supranational/blst/bindings/go"
)

// QCBuilder is a structure for building a QC.
type QCBuilder struct {
	// aggregated signature
	Aggregate crypto.Signature
	// set of validators who have voted
	Voted map[uint64]struct{}
	// number of validators who have voted
	Count uint64
	bls   crypto.BLS
}

// NewQCBuilder creates a new QCBuilder.
func NewQCBuilder(vals *types.ValidatorList) *QCBuilder {
	res := &QCBuilder{
		Aggregate: &crypto.P2Aggregate{
			Aggregate: new(blst.P2Aggregate),
		},
		Voted: make(map[uint64]struct{}),
	}
	return res
}

// Add adds a vote to the QC.
func (qcb *QCBuilder) Add(msg *types.Message) error {
	// check that the node has not already voted for this round
	if _, ok := qcb.Voted[msg.ValIndex]; ok {
		return hotcommon.ErrAlreadyVoted
	}
	// restore signature from compressed representation
	sig := &crypto.P2Affine{
		Signature: new(blst.P2Affine),
	}
	err := sig.Uncompress(msg.Signature)
	if err != nil {
		return err
	}
	// add signature to the aggregate
	if err := qcb.bls.Aggregate(qcb.Aggregate, sig); err != nil {
		return err
	}
	// add validator to the list of voters
	qcb.Voted[msg.ValIndex] = struct{}{}
	// increment counter
	qcb.Count++
	return nil
}

// GetQuorum returns the built QC.
func (qcb *QCBuilder) GetQuorum() *types.QC {
	// create a new QC
	qc := types.NewQC(qcb.Count)
	// compress the aggregate
	qc.Signature = qcb.Aggregate.(*crypto.P2Aggregate).Aggregate.ToAffine().Compress()
	// add the list of voters
	for k, _ := range qcb.Voted {
		qc.ValIndexes = append(qc.ValIndexes, k)
	}
	return qc
}
