package core

import (
	"io"

	"github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// newRoundState возвращает новый раунд консенсуса
func newRoundState(view types.View, proposal types.Proposal, qcbuilder *QCBuilder) *roundState {
	return &roundState{
		View:      &view,
		Proposal:  &proposal,
		QCBuilder: qcbuilder,
	}
}

// roundState описывает один раунд консенсуса
type roundState struct {
	*types.View
	Proposal  *types.Proposal
	QCBuilder *QCBuilder
}

func (s *roundState) DecodeRLP(stream *rlp.Stream) error {
	var ss struct {
		View      types.View
		Proposal  types.Proposal
		QCBuilder QCBuilder
	}

	if err := stream.Decode(&ss); err != nil {
		return err
	}
	s.View = &ss.View
	s.Proposal = &ss.Proposal
	s.QCBuilder = &ss.QCBuilder

	return nil
}

func (s *roundState) EncodeRLP(w io.Writer) error {
	return rlp.Encode(w, []interface{}{&s.View, &s.Proposal, &s.QCBuilder})
}
