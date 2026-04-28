package types

import (
	"fmt"
	"io"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// Message describes the message structure.
type Message struct {
	// message code
	Dom crypto.Domain
	// part of the message depending on the code
	Content interface{}
	// consensus round
	UsedViewNumber uint64
	// quorum certificate
	QC *QC
	// validator index
	ValIndex uint64
	// compressed representation of the validator's signature
	Signature []byte
}

func (m *Message) EncodeRLP(writer io.Writer) error {
	// extract block or vote based on the message code
	switch m.Content.(type) {
	case *ProposeBlock:
		// if a block was proposed, compute its hash
		content := m.Content.(*ProposeBlock).Proposal.(*types.Block)
		return rlp.Encode(writer, []interface{}{uint8(m.Dom), content, m.UsedViewNumber, m.ValIndex, m.Signature, m.QC})
	case *Vote:
		// if this is a vote for a block, its hash is already contained in the message
		content := m.Content.(*Vote)
		return rlp.Encode(writer, []interface{}{uint8(m.Dom), content, m.UsedViewNumber, m.ValIndex, m.Signature, m.QC})
	}
	return fmt.Errorf("unsupported message content type: %T", m.Content)
}

func (m *Message) DecodeRLP(stream *rlp.Stream) error {
	_, err := stream.List()
	if err != nil {
		return err
	}

	// Dom
	if err := stream.Decode(&m.Dom); err != nil {
		return err
	}

	// Content
	switch m.Dom {
	case crypto.DomainPropose:
		var block types.Block
		if err := stream.Decode(&block); err != nil {
			return fmt.Errorf("decode block: %w", err)
		}
		m.Content = &ProposeBlock{Proposal: &block}

	case crypto.DomainVote:
		var vote Vote
		if err := stream.Decode(&vote); err != nil {
			return fmt.Errorf("decode vote: %w", err)
		}
		m.Content = &vote

	default:
		return fmt.Errorf("unknown domain: %d", m.Dom)
	}

	// UsedViewNumber
	if err := stream.Decode(&m.UsedViewNumber); err != nil {
		return err
	}

	// ValIndex
	if err := stream.Decode(&m.ValIndex); err != nil {
		return err
	}

	// Signature
	if err := stream.Decode(&m.Signature); err != nil {
		return err
	}

	// QC
	if err := stream.Decode(&m.QC); err != nil {
		return err
	}

	return stream.ListEnd()
}

// Domain returns the message code.
func (m *Message) Domain() crypto.Domain {
	return m.Dom
}

// BytesForCrypter returns the serialized representation of the message.
func (m *Message) BytesForCrypter() ([]byte, error) {
	var hash common.Hash
	switch m.Content.(type) {
	case *ProposeBlock:
		// if a block was proposed, compute its hash
		blockHash := m.Content.(*ProposeBlock).Proposal.Hash()
		hash = crypto.RLPHash([]interface{}{blockHash, m.UsedViewNumber})
	case *Vote:
		// if this is a vote for a block, its hash is already contained in the message
		vote := m.Content.(*Vote)
		hash = crypto.RLPHash([]interface{}{vote.PreviousViewNumber, vote.BlockHash})
	}
	return hash[:], nil
}

// ProposeBlock block proposal message from the leader.
type ProposeBlock struct {
	// proposal
	Proposal Proposal
}

// Vote validator's vote for a block.
type Vote struct {
	// round number of the block
	PreviousViewNumber uint64
	// block hash
	BlockHash common.Hash
}
