package types

import (
	"bytes"
	"sync"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/rlp"
)

// QCChain симуляция цепочки QC (временно)
type QCChain struct {
	chain map[uint64]*QC
	mu    sync.Mutex
}

// AddQC добавляет QC в БД
func (p QCChain) AddQC(viewNumber uint64, qc QC) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, exists := p.chain[viewNumber]; !exists {
		return false
	}
	p.chain[viewNumber] = &qc
	return true
}

// AddQC удаляет QC из БД
func (p QCChain) RemoveQC(viewNumber uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()

	delete(p.chain, viewNumber)
}

// GetQC удаляет QC из БД
func (p QCChain) GetQC(viewNumber uint64) (*QC, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	qc, ok := p.chain[viewNumber]
	return qc, ok
}

// GetLastQC возвращает QC на последнем View
func (p QCChain) GetLastQC() (*QC, uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()

	var maxViewNumber uint64 = 0
	for viewNumber, _ := range p.chain {
		if viewNumber > maxViewNumber {
			maxViewNumber = viewNumber
		}
	}
	return p.chain[maxViewNumber], maxViewNumber
}

// ProposeBlock как Vote но содержит сам блок вместо хэша.
// Отправляется лидером единожды в начале раунда.
type ProposeBlock struct {
	Proposal Proposal
}

// Vote структура данных голоса за QC
type Vote struct {
	BlockHash common.Hash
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

func (qc *QC) BytesForCrypter() []byte {
	// подписываются лишь часть сообщения зависящая от его типа
	// и раунд консенсуса
	buf := new(bytes.Buffer)
	err := rlp.Encode(buf, []interface{}{qc.PreviousBlockHash, *qc.View})
	if err != nil {
		return nil
	}
	return buf.Bytes()
}
