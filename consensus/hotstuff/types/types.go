package types

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
)

type QCChain map[uint64]*QC

// AddQC добавляет QC в БД
func (p QCChain) AddQC(viewNumber uint64, qc QC) bool {
	if _, exists := p[viewNumber]; !exists {
		return false
	}
	p[viewNumber] = &qc
	return true
}

// AddQC удаляет QC из БД
func (p QCChain) RemoveQC(viewNumber uint64) {
	delete(p, viewNumber)
}

// GetQC удаляет QC из БД
func (p QCChain) GetQC(viewNumber uint64) (*QC, bool) {
	qc, ok := p[viewNumber]
	return qc, ok
}

// ProposeBlock как Vote но содержит сам блок вместо хэша.
// Отправляется лидером единожды в начале раунда.
type ProposeBlock struct {
	View          *View
	Proposal      Proposal
	JustifyNumber uint64
}

// Vote структура данных голоса за QC
type Vote struct {
	BlockHash common.Hash
}

// NewView структура данных сообщения отправляемого узлом
// лидеру в конце раунда консенсуса.
type NewView struct {
}

// QC структура данных сертификата кворума
type QC struct {
	ViewNumber *View
	BLockHash  common.Hash
	PublicKeys []crypto.PublicKey
	Sig        crypto.Signature
}

// Domain возвращает пространство подписей для данного типа
func (qc *ProposeBlock) Domain() crypto.Domain {
	return crypto.DomainPropose
}

// Domain возвращает пространство подписей для данного типа
func (qc *QC) Domain() crypto.Domain {
	return crypto.DomainQC
}

// Domain возвращает пространство подписей для данного типа
func (msg *Vote) Domain() crypto.Domain {
	return crypto.DomainVote
}

// Domain возвращает пространство подписей для данного типа
func (msg *NewView) Domain() crypto.Domain {
	return crypto.DomainNewView
}
