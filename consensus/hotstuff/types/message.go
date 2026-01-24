package types

import (
	"io"

	"github.com/ethereum/go-ethereum/rlp"
)

const (
	MsgProposeBlock uint8 = iota
	MsgVote
	MsgNewView
)

type Message struct {
	Code    uint8
	Msg     []byte
	View    *View
	Justify *QC
}

// ==============================================
//
// define the functions that needs to be provided for rlp Encoder/Decoder.

// EncodeRLP serializes m into the Ethereum RLP format.
func (m *Message) EncodeRLP(w io.Writer) error {
	return rlp.Encode(w, []interface{}{m.Code, m.Msg, *m.View, *m.Justify})
}

// DecodeRLP implements rlp.Decoder, and load the consensus fields from a RLP stream.
func (m *Message) DecodeRLP(s *rlp.Stream) error {
	var msg struct {
		Code    uint8
		Msg     []byte
		View    View
		Justify QC
	}

	if err := s.Decode(&msg); err != nil {
		return err
	}

	m.Code, m.Msg, m.View, m.Justify = msg.Code, msg.Msg, &msg.View, &msg.Justify
	return nil
}

func (m *Message) DecodeMsgVal(val interface{}) error {
	return rlp.DecodeBytes(m.Msg, val)
}

func EncodeMsgVal(val interface{}) ([]byte, error) {
	return rlp.EncodeToBytes(val)
}
