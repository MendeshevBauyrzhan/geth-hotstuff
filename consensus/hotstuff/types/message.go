package types

import (
	"bytes"
	"io"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/rlp"
)

// Message
type Message struct {
	// код сообщения
	Dom crypto.Domain
	// часть сообщения зависящая от кода
	Msg interface{}
	// раунд консенсуса
	ViewNumber uint64
	// сертификат кворума
	Justify *QC
	// публичный ключ
	ValIndex uint64
	// подпись
	Signature crypto.Signature
}

// Domain возвращает пространство подписей для данного сообщения
func (m *Message) Domain() crypto.Domain {
	return m.Dom
}

// BytesForCrypter сериализуют сообщение для подписания
func (m *Message) BytesForCrypter() []byte {
	// подписываются лишь часть сообщения зависящая от его типа
	// и раунд консенсуса
	buf := new(bytes.Buffer)

	var blockHash common.Hash
	switch m.Msg.(type) {
	case *ProposeBlock:
		blockHash = m.Msg.(ProposeBlock).Proposal.Hash()
	case *Vote:
		blockHash = m.Msg.(Vote).BlockHash
	}

	err := rlp.Encode(buf, []interface{}{blockHash, m.ViewNumber})
	if err != nil {
		return nil
	}
	return buf.Bytes()
}

// EncodeRLP сериализует в RLP формат.
func (m *Message) EncodeRLP(w io.Writer) error {
	return rlp.Encode(w, []interface{}{m.Dom, m.Msg, m.ViewNumber, *m.Justify, m.ValIndex, m.Signature})
}

// DecodeRLP анмаршалит из RLP формата.
func (m *Message) DecodeRLP(s *rlp.Stream) error {
	var msg struct {
		Dom        crypto.Domain
		Msg        []byte
		ViewNumber uint64
		Justify    QC
		ValIndex   uint64
		Signature  crypto.Signature
	}

	if err := s.Decode(&msg); err != nil {
		return err
	}
	var payload interface{}
	switch msg.Dom {
	case crypto.DomainPropose:
		var proposeBlock ProposeBlock
		if err := rlp.DecodeBytes(msg.Msg, &proposeBlock); err != nil {
			return err
		}
		payload = proposeBlock
	case crypto.DomainVote:
		var vote Vote
		if err := rlp.DecodeBytes(msg.Msg, &vote); err != nil {
			return err
		}
		payload = vote
	default:
		payload = nil
	}

	m.Dom, m.Msg, m.ViewNumber, m.Justify, m.ValIndex, m.Signature = msg.Dom, payload, msg.ViewNumber, &msg.Justify, msg.ValIndex, msg.Signature
	return nil
}
