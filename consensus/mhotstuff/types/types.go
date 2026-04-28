package types

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// QC structure of the quorum certificate.
type QC struct {
	// round number referenced by the certificate
	PreviousViewNumber uint64
	// block hash referenced by the certificate
	BlockHash common.Hash
	// set of validators who signed the certificate
	ValIndexes []uint64
	// compressed representation of the signature aggregate
	Signature []byte
}

func (qc *QC) String() string {
	buf := new(bytes.Buffer)
	buf.WriteString("QC = ")
	buf.WriteString(fmt.Sprintf("pvn: %d | ", qc.PreviousViewNumber))
	buf.WriteString(fmt.Sprintf("bh: %s | ", qc.BlockHash.Hex()))
	buf.WriteString(fmt.Sprintf("vi: %v | ", qc.ValIndexes))
	buf.WriteString(fmt.Sprintf("sig: %s", hex.EncodeToString(qc.Signature)))
	return buf.String()
}

// Expands checks whether the quorum certificate extends the given slot.
func (qc *QC) Expands(rs *RoundSlot) bool {
	return qc.PreviousViewNumber == rs.UsedViewNumber && qc.BlockHash == rs.BlockHash
}

// IsSame checks the identity of two QCs.
// (must be called after validating both QCs)
func (qc *QC) IsSame(qc2 *QC) bool {
	// the set of validators and the signature may differ
	return qc.BlockHash == qc2.BlockHash && qc.PreviousViewNumber == qc2.PreviousViewNumber
}

// NewQC returns a new quorum certificate.
func NewQC(twoFplusOne uint64) *QC {
	return &QC{
		ValIndexes: make([]uint64, 0, twoFplusOne),
	}
}

// BytesForCrypter returns the serialized representation of the message.
func (qc *QC) BytesForCrypter() ([]byte, error) {
	data := crypto.RLPHash([]interface{}{qc.PreviousViewNumber, qc.BlockHash})
	return data[:], nil
}

// Domain returns the message code.
func (qc *QC) Domain() crypto.Domain {
	return crypto.DomainVote
}

// RoundSlot data structure stored for a single round.
type RoundSlot struct {
	// quorum certificate
	QC *QC
	// block hash
	BlockHash common.Hash
	// block (can be cleared after committing to the blockchain)
	Proposal Proposal
	// block height in the blockchain
	Height uint64
	// round number
	UsedViewNumber uint64
	// signature
	Signature []byte
}

func (rs *RoundSlot) String() string {
	buf := new(bytes.Buffer)
	buf.WriteString("RoundSlot = ")

	buf.WriteString(fmt.Sprintf("h: %d | ", rs.Height))
	buf.WriteString(fmt.Sprintf("bh: %s | ", rs.BlockHash.Hex()))
	buf.WriteString(fmt.Sprintf("uvn: %d | ", rs.UsedViewNumber))
	buf.WriteString(fmt.Sprintf("sig: %s | ", hex.EncodeToString(rs.Signature)))

	if rs.QC != nil {
		buf.WriteString("\n")
		buf.WriteString(rs.QC.String())
	} else {
		buf.WriteString("QC: nil")
	}
	return buf.String()
}

func (rs *RoundSlot) EncodeRLP(w io.Writer) error {
	var enc struct {
		QC             QC
		BlockHash      common.Hash
		Block          *types.Block `rlp:"nil"`
		Height         uint64
		UsedViewNumber uint64
		Signature      []byte
	}

	if rs.QC == nil {
		return fmt.Errorf("QC is nil")
	}
	enc.QC = *rs.QC

	if rs.Proposal != nil {
		block, ok := rs.Proposal.(*types.Block)
		if !ok {
			return fmt.Errorf("invalid proposal type: %T", rs.Proposal)
		}
		enc.Block = block
	}

	enc.BlockHash = rs.BlockHash
	enc.Height = rs.Height
	enc.UsedViewNumber = rs.UsedViewNumber
	enc.Signature = rs.Signature

	return rlp.Encode(w, enc)
}

func (rs *RoundSlot) DecodeRLP(stream *rlp.Stream) error {
	var dec struct {
		QC             QC
		BlockHash      common.Hash
		Block          *types.Block `rlp:"nil"`
		Height         uint64
		UsedViewNumber uint64
		Signature      []byte
	}

	if err := stream.Decode(&dec); err != nil {
		return err
	}

	// Check hash
	if dec.Block != nil && dec.Block.Hash() != dec.BlockHash {
		return fmt.Errorf("block hash mismatch")
	}

	rs.QC = &dec.QC
	rs.BlockHash = dec.BlockHash
	rs.Height = dec.Height
	rs.UsedViewNumber = dec.UsedViewNumber
	rs.Signature = dec.Signature

	if dec.Block != nil {
		rs.Proposal = dec.Block
	} else {
		rs.Proposal = nil
	}

	return nil
}

// NewRoundSlot returns a new round slot.
func NewRoundSlot(twoFplusOne uint64) *RoundSlot {
	return &RoundSlot{
		QC: NewQC(twoFplusOne),
	}
}

// Proposal interface for HotStuff protocol proposals.
type Proposal interface {
	// Number returns the height of the proposal.
	Number() *big.Int
	// Hash returns the hash of the proposal.
	Hash() common.Hash
}

// require that Ethereum block conforms to Proposal (otherwise the code will not compile).
var _ Proposal = &types.Block{}
