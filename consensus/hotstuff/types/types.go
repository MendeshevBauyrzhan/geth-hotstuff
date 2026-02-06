package types

import (
	"sync"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
)

type QCExtra struct {
	QC *QC
	// hashes[0] -- хэш самого блока
	// hashes[1] -- хэш родительского блока
	hashes   [2]common.Hash
	Proposal Proposal
}

// QCChain симуляция цепочки QC (временно)
type QCChain struct {
	Chain map[uint64]*QCExtra
	mu    sync.Mutex
}

// Add добавляет QC в БД
func (p *QCChain) Add(viewNumber uint64, qc *QCExtra) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, exists := p.Chain[viewNumber]; !exists {
		return false
	}
	p.Chain[viewNumber] = qc
	return true
}

// Add удаляет QC из БД
func (p *QCChain) Remove(viewNumber uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()

	delete(p.Chain, viewNumber)
}

// Get удаляет QC из БД
func (p *QCChain) Get(viewNumber uint64) (*QCExtra, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	qc, ok := p.Chain[viewNumber]
	return qc, ok
}

// GetLast возвращает QC на последнем View
func (p *QCChain) GetLast() (*QCExtra, uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()

	// функция должна найти highQC в симуляции цепочки QC
	// при этом нужно учитвать что в QCChain могут быть разрывы
	// поэтому нужно начинать с максимального по view QC
	// и дальше идти по цепочке назад пока не обнаружим разрыв
	// первый после разрыва QC и будет highQC
	// если же разрыв не был обнаружен то значит highQC это и есть
	// максимальный по view QC

	var maxViewNumber uint64 = 0
	for viewNumber, _ := range p.Chain {
		if viewNumber > maxViewNumber {
			maxViewNumber = viewNumber
		}
	}
	return p.Chain[maxViewNumber], maxViewNumber
}

// ProposeBlock как Vote но содержит сам блок вместо хэша.
// Отправляется лидером единожды в начале раунда.
type ProposeBlock struct {
	Proposal Proposal
}

// Vote структура данных голоса за QC
type Vote struct {
	ParentHash common.Hash
	BlockHash  common.Hash
}

// QC структура данных сертификата кворума
type QC struct {
	View              *View
	PreviousBlockHash common.Hash
	Validators        []Validator
	Sig               crypto.Signature
}

func (qc *QC) Domain() crypto.Domain {
	return crypto.DomainVote
}
