package types

import (
	"fmt"
	"io"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// Message описывает структуру сообщения.
type Message struct {
	// код сообщения
	Dom crypto.Domain
	// часть сообщения зависящая от кода
	Content interface{}
	// раунд консенсуса
	UsedViewNumber uint64
	// сертификат кворума
	QC *QC
	// индекс валидатора
	ValIndex uint64
	// сжатое представление подписи валидатора
	Signature []byte
}

func (m *Message) EncodeRLP(writer io.Writer) error {
	// извлекаем блок или голос исходя из кода сообщения
	switch m.Content.(type) {
	case *ProposeBlock:
		// если был предложен блок то вычисляем его хэш
		content := m.Content.(*ProposeBlock).Proposal.(*types.Block)
		return rlp.Encode(writer, []interface{}{uint8(m.Dom), content, m.UsedViewNumber, m.ValIndex, m.Signature, m.QC})
	case *Vote:
		// если это голос за блока то его хэш уже содержиться в сообщений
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

// Domain возвращает код сообщения.
func (m *Message) Domain() crypto.Domain {
	return m.Dom
}

// BytesForCrypter возвращает сериализованное представление сообщения.
func (m *Message) BytesForCrypter() ([]byte, error) {
	var hash common.Hash
	switch m.Content.(type) {
	case *ProposeBlock:
		// если был предложен блок то вычисляем его хэш
		blockHash := m.Content.(*ProposeBlock).Proposal.Hash()
		hash = crypto.RLPHash([]interface{}{blockHash, m.UsedViewNumber})
	case *Vote:
		// если это голос за блока то его хэш уже содержиться в сообщений
		vote := m.Content.(*Vote)
		hash = crypto.RLPHash([]interface{}{vote.PreviousViewNumber, vote.BlockHash})
	}
	return hash[:], nil
}

// ProposeBlock сообщение предложения блока лидером.
type ProposeBlock struct {
	// предложение
	Proposal Proposal
}

// Vote голос валидатора за блок.
type Vote struct {
	// номер раунда блока
	PreviousViewNumber uint64
	// хэш блока
	BlockHash common.Hash
}
