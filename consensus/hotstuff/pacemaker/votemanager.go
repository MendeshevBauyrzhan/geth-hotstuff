package pacemaker

import (
	"context"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/rlp"
)

type VoteLot struct {
	votes  map[types.Vote]*QCBuilder
	voted  map[uint64]struct{}
	lotMu  sync.Mutex
	timer  <-chan time.Time
	ctx    context.Context
	cancel context.CancelFunc
}

func (c *HotStuffPacemaker) computeLiederTimeout() time.Duration {
	base := c.minTimeout + time.Duration(len(c.validators.IndexToVal))*c.deltaTimeout
	base = base * (1 << c.timeoutLiederCount.Load())
	// экспоненциальный бэкоф
	// защита от переполнения shift
	if c.timeoutLiederCount.Load() > 30 {
		c.timeoutLiederCount.Store(30)
	}
	if base > c.maxTimeout {
		base = c.maxTimeout
	}
	return base
}

func (c *HotStuffPacemaker) waiter(view uint64, lot *VoteLot) {
	lotValue := lot.getLot()
	select {
	case <-lotValue.timer:
		c.timeoutLiederCount.Add(1)
	case <-lotValue.ctx.Done():
		c.timeoutLiederCount.Store(0)
	}
	c.vmMu.Lock()
	defer c.vmMu.Unlock()

	// удаляем nil лоты
	for i, v := range c.vm {
		if v == nil {
			delete(c.vm, i)
		}
	}
	// nil свой лот
	c.vm[view] = nil
}

func (c *HotStuffPacemaker) getLotPointer(view uint64) (*VoteLot, bool) {
	c.vmMu.RLock()
	defer c.vmMu.RUnlock()
	lot, ok := c.vm[view]
	return lot, ok
}

func (c *HotStuffPacemaker) setLotPointer(view uint64, lot *VoteLot) {
	c.vmMu.Lock()
	defer c.vmMu.Unlock()
	c.vm[view] = lot
}

func (vl *VoteLot) getLot() VoteLot {
	vl.lotMu.Lock()
	defer vl.lotMu.Unlock()
	return *vl
}

func (c *HotStuffPacemaker) ProcessVote(vote *types.Message) {
	voteData, ok := vote.Content.(types.Vote)
	if !ok {
		return
	}

	lot, ok := c.getLotPointer(vote.UsedViewNumber)
	// получение указателя можно безопасно проводить конкурентно
	if !ok {
		// инициализация пустого тоже можно проводить конкурентно
		ctx, cancel := context.WithCancel(context.Background())
		lot = &VoteLot{
			votes:  make(map[types.Vote]*QCBuilder),
			voted:  make(map[uint64]struct{}),
			timer:  time.After(c.computeLiederTimeout()),
			ctx:    ctx,
			cancel: cancel,
		}
		c.setLotPointer(vote.UsedViewNumber, lot)
		go c.waiter(vote.UsedViewNumber, lot)
	} else if lot == nil {
		return
	}

	if voteData.BlockHash == (common.Hash{}) {
		isCorrect := vote.UsedViewNumber >= vote.QC.CurrentViewNumber && vote.UsedViewNumber <= vote.QC.CurrentViewNumber+c.reuseWindow
		isCorrect = isCorrect && vote.QC.Expands(c.getPrepareQC())
		isCorrect = isCorrect && !c.qcStorage.HasQC(vote.UsedViewNumber)
		if isCorrect {
			// формируем блок и отправляем
			c.sendNewProposal(vote.UsedViewNumber, vote.QC)
			// нужно отправить в канал
			lot.cancel()
			return
		}
	}

	// случай синхронизации
	// // 4) Синхронизация. Если есть QC для которого у нас есть продолжение то отправляем его ему.
	//// Если же есть QC которые расширяют PRE-COMMIT и у него PREPARE - меньше нашего
	//// то отправляем ему выравнивание.
	if c.qcStorage.HasQC(vote.UsedViewNumber) {
		next := c.qcStorage.GetNext(vote.UsedViewNumber)
		if next != nil {
			// проверяем что QC и хэши одинаковые
			current, _ := c.qcStorage.GetQCExtra(vote.UsedViewNumber)
			// теперь сравниваем
			if current.QC.IsSame(vote.QC) && current.BlockHash == voteData.BlockHash {
				// можем отправлять выравнивание
				msg := &types.Message{
					Dom:            crypto.DomainPropose,
					Content:        c.backend.BlockReader.GetBlock(next.BlockHash, next.Height),
					UsedViewNumber: next.UsedViewNumber,
					QC:             next.QC,
					ValIndex:       c.validators.CalcProposer(next.UsedViewNumber),
					Signature:      next.Signature,
				}
				payload, _ := rlp.EncodeToBytes(msg)
				c.backend.SendPeer(c.validators.GetByIndex(vote.ValIndex), payload)
			}
		}
	} else if vote.QC.Expands(c.getPrecommitQC()) {
		// TODO: проверка того что vote выше PREPARE-QC
		// можем отправлять выравнивание
		prepareQC := *c.getPrepareQC()
		msg := &types.Message{
			Dom:            crypto.DomainPropose,
			Content:        prepareQC.Proposal,
			UsedViewNumber: prepareQC.UsedViewNumber,
			QC:             prepareQC.QC,
			ValIndex:       c.validators.CalcProposer(prepareQC.UsedViewNumber),
			Signature:      prepareQC.Signature,
		}
		payload, _ := rlp.EncodeToBytes(msg)
		c.backend.SendPeer(c.validators.GetByIndex(vote.ValIndex), payload)
	}

	// являемся ли мы лидером для раунда указанного сообщения
	if c.validators.CalcProposer(vote.UsedViewNumber) != c.backend.Self {
		return
	}
	// необходимо проверить что мы правильный лидер относительно vote.PreviousViewNumber и reuseWindow

	// сбор голосов
	// если хэша блока еще нету
	lot.lotMu.Lock()
	defer lot.lotMu.Unlock()
	qcb, ok := lot.votes[voteData]
	if !ok {
		if (vote.UsedViewNumber-voteData.PreviousViewNumber-1)%c.reuseWindow == 0 {
			qcb = NewQCBuilder(c.validators)
		}
		lot.votes[voteData] = qcb
	}
	if qcb == nil {
		return
	}
	if _, ok = lot.voted[vote.ValIndex]; ok {
		return
	}
	lot.voted[vote.ValIndex] = struct{}{}
	qcb.Add(vote)
	// 2f+1 голосов
	f := (len(c.validators.IndexToVal) - 1) / 3
	if qcb.Count == uint64(2*f+1) {
		aggregate := qcb.GetQuorum()
		aggregate.PreviousViewNumber = voteData.PreviousViewNumber
		aggregate.BlockHash = voteData.BlockHash
		aggregate.CurrentViewNumber = vote.UsedViewNumber
		// если можем предложить
		if aggregate.Expands(c.getPrepareQC()) {
			c.sendNewProposal(vote.UsedViewNumber, aggregate)
		} else {
			// если мы не можем предложить то отправляем следующим лидерам
			nextLieders := make(map[types.Validator]common.Address, c.reuseWindow)
			for i := uint64(0); i < c.reuseWindow; i++ {
				index := c.validators.CalcProposer(aggregate.CurrentViewNumber + uint64(i) + 1)
				nextLieders[*c.validators.GetByIndex(index)] = c.validators.ValToAddress[*c.validators.GetByIndex(index)]
			}
			msg := &types.Message{
				Dom:            crypto.DomainVote,
				Content:        &types.Vote{BlockHash: hotcommon.EmptyInputHash},
				QC:             aggregate,
				ValIndex:       c.backend.Self,
				UsedViewNumber: vote.UsedViewNumber,
			}
			msg.Signature, _ = c.bls.Sign(msg, c.backend.SecretKey)
			data, _ := rlp.EncodeToBytes(msg)
			vals := *c.validators
			vals.ValToAddress = nextLieders
			c.backend.Gossip(&vals, data)
		}
		lot.cancel()
		return
	}
	// кворум уже не соберется
	if len(lot.voted) > f {
		lot.cancel()
	}
}

func (c *HotStuffPacemaker) sendNewProposal(view uint64, qc *types.QC) {
	msg := &types.Message{
		Dom:            crypto.DomainPropose,
		Content:        c.backend.BuildBlock(),
		UsedViewNumber: view,
		QC:             qc,
		ValIndex:       c.backend.Self,
	}
	msg.Signature, _ = c.bls.Sign(msg, c.backend.SecretKey)
	payload, _ := rlp.EncodeToBytes(msg)
	c.backend.Broadcast(c.validators, payload)
}
