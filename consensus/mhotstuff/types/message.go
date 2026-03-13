package types

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
)

// MessageEvent событие сообщения. Отправляется и принимается консенсусом.
type MessageEvent struct {
	// код сообщения протокола
	Code uint8
	// сериализованное представление сообщения
	Payload []byte
}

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
		blockHash := m.Content.(ProposeBlock).Proposal.Hash()
		hash = crypto.RLPHash([]interface{}{blockHash, m.UsedViewNumber})
	case *Vote:
		// если это голос за блока то его хэш уже содержиться в сообщений
		vote := m.Content.(Vote)
		hash = crypto.RLPHash([]interface{}{vote, m.UsedViewNumber})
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
