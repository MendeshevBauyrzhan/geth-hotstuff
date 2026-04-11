package pacemaker

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
	"github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/rlp"
)

// VoteSlot слот голосования за один раунд.
type VoteSlot struct {
	// разные сборщики QC для разных блоков в одном view
	votes map[types.Vote]*QCBuilder
	// проголосовавшие валидаторы
	voted  map[uint64]struct{}
	lotMu  sync.Mutex
	timer  <-chan time.Time
	ctx    context.Context
	cancel context.CancelFunc
}

// computeLiederTimeout() реализует вычисление таймаута лидера.
func (hp *HotStuffPacemaker) computeLiederTimeout() time.Duration {
	// базовый таймаут = минимальный + прибавка на валидатора * количество валидаторов
	base := hp.MinTimeout + time.Duration(len(hp.Validators.IndexToVal))*hp.DeltaTimeout
	// экспоненциальное увеличение в зависимости от количества таймаутов произошедших подряд
	base = base * (1 << hp.timeoutLiederCount.Load())
	// количество таймаутов не может быть больше 30
	// так как иначе произойдет переполнение uint64
	if hp.timeoutLiederCount.Load() > 30 {
		hp.timeoutLiederCount.Store(30)
	}
	// проверка на превышение максимального таймаута
	if base > hp.MaxTimeout {
		base = hp.MaxTimeout
	}
	return base
}

// getSlotPointer возвращает лот голосования за view
func (hp *HotStuffPacemaker) getSlotPointer(view uint64) (*VoteSlot, bool) {
	hp.vmMu.RLock()
	defer hp.vmMu.RUnlock()
	lot, ok := hp.vm[view]
	return lot, ok
}

// setSlotPointer устанавливает лот голосования за view
func (hp *HotStuffPacemaker) setSlotPointer(view uint64, lot *VoteSlot) {
	hp.vmMu.Lock()
	defer hp.vmMu.Unlock()
	hp.vm[view] = lot
}

// getSlot возвращает значения слота
func (vl *VoteSlot) getSlot() VoteSlot {
	vl.lotMu.Lock()
	defer vl.lotMu.Unlock()
	return *vl
}

// waiter функция ожидания голосов за определенный view.
func (hp *HotStuffPacemaker) waiter(view uint64, lot *VoteSlot) {
	// получение значения слота
	lotValue := lot.getSlot()
	// ожидаем либо таймаут либо сбор кворума
	select {
	case <-lotValue.timer:
		hp.timeoutLiederCount.Add(1)
	case <-lotValue.ctx.Done():
		hp.timeoutLiederCount.Store(0)
	}
	// очистка nil слотов
	hp.vmMu.Lock()
	defer hp.vmMu.Unlock()

	// удаляем nil лоты
	for i, v := range hp.vm {
		if v == nil {
			delete(hp.vm, i)
		}
	}
	// устанавливаем свой слот в nil
	hp.vm[view] = nil
}

// ProcessVote обрабатывает один голос.
func (hp *HotStuffPacemaker) ProcessVote(msg *types.Message) {
	// извлечение голоса
	vote, ok := msg.Content.(*types.Vote)
	if !ok {
		return
	}
	hp.Logger.Debug("ProcessVote", "vote", vote)

	if vote.BlockHash != hp.GenesisHash || vote.PreviousViewNumber != 0 {
		// проверка агрегата
		verify, err := hp.VerifyQC(msg.QC)
		if err != nil && !verify {
			hp.Logger.Warn("QC verification error", "err", err, "msg", msg)
			return
		}
	} else {
		hp.Logger.Debug("QC verification passed for genesis", "msg", msg)
	}

	// проверка того что являемся ли мы лидером для раунда указанного в сообщения
	if hp.Validators.CalcProposer(msg.UsedViewNumber) != hp.Self {
		return
	}

	hp.Logger.Debug("I am lieder", "id", hp.Self)

	// получение слота за view голоса
	lot, ok := hp.getSlotPointer(msg.UsedViewNumber)
	// если слот еще не создан
	if !ok {
		// создаем слот и запускаем waiter с контекстом
		ctx, cancel := context.WithCancel(context.Background())
		lot = &VoteSlot{
			votes:  make(map[types.Vote]*QCBuilder),
			voted:  make(map[uint64]struct{}),
			timer:  time.After(hp.computeLiederTimeout()),
			ctx:    ctx,
			cancel: cancel,
		}
		hp.setSlotPointer(msg.UsedViewNumber, lot)
		go hp.waiter(msg.UsedViewNumber, lot)
		hp.Logger.Debug("Started waiter and created lot")
	} else if lot == nil {
		hp.Logger.Debug("lot is nil")
		return
	}

	// если этот валидатор голосовал в этом view то, отклоняем его голос
	if _, ok = lot.voted[msg.ValIndex]; ok {
		hp.Logger.Debug("already voted")
		return
	}

	// выравнивание PREPARE
	if msg.QC.Expands(hp.getPrecommitSlot()) {
		if vote.PreviousViewNumber <= hp.getPrepareSlot().UsedViewNumber && vote.BlockHash != hp.getPrepareSlot().BlockHash {
			// можем отправлять выравнивание
			prepareSlot := *hp.getPrepareSlot()
			if prepareSlot.Proposal == nil {
				prepareSlot.Proposal = hp.BlockChain.GetBlock(prepareSlot.BlockHash, prepareSlot.Height)
			}
			hp.sendProposal(&prepareSlot, msg.ValIndex)
			hp.Logger.Debug("prepare fixing")
			return
		}
	}
	// синхронизация
	if next := hp.QCStorage.GetNextSlot(vote.PreviousViewNumber); next != nil {
		if next.QC.BlockHash == vote.BlockHash && next.QC.PreviousViewNumber == vote.PreviousViewNumber {
			next.Proposal = hp.BlockChain.GetBlock(next.BlockHash, next.Height)
			hp.sendProposal(next, msg.ValIndex)
			hp.Logger.Debug("sent sync")
			return
		}
	}

	// если голос нельзя было использовать для выравнивания PREPARE или синхронизации
	// значит обрабатываем как голос
	lot.lotMu.Lock()
	defer lot.lotMu.Unlock()
	qcb, ok := lot.votes[*vote]
	// если QCBuilder ещё не был создан
	if !ok {
		// создаем QCBuilder
		qcb = NewQCBuilder(hp.Validators)
		lot.votes[*vote] = qcb
		hp.Logger.Debug("Create new QC builder!")
	}
	// добавляем подпись в агрегат
	err := qcb.Add(msg)
	if err != nil {
		log.Warn("QC add error", "err", err)
		return
	}
	hp.Logger.Debug("sig added to aggr")
	// помечаем что валидатор уже проголосовал
	lot.voted[msg.ValIndex] = struct{}{}
	// если кворум собран
	if qcb.Count == 2*hp.F()+1 {
		hp.Logger.Debug("quorum is ready")
		// формируем QC
		aggregate := qcb.GetQuorum()
		fmt.Println(aggregate.String())
		aggregate.PreviousViewNumber = vote.PreviousViewNumber
		aggregate.BlockHash = vote.BlockHash
		// слот к отправке
		slotToSent := &types.RoundSlot{}
		slotToSent.QC = aggregate
		slotToSent.UsedViewNumber = msg.UsedViewNumber
		hp.sendProposal(slotToSent, msg.ValIndex)
		// прерываем ожидание если кворум был собран
		lot.cancel()
		return
	}
}

// sendProposal отправляет сообщение ProposeBlock
func (hp *HotStuffPacemaker) sendProposal(rs *types.RoundSlot, valIndex uint64) {
	// если передан пустой слот выходим
	if rs.QC == nil {
		hp.Logger.Debug("Send proposal got nil rs")
		return
	}
	// необходима ли распространение
	isNeedBroadCast := false
	// если блок слота пуст
	if rs.Proposal == nil {
		hp.Logger.Debug("Need broadcast")
		// создаем блок
		var err error
		rs.Proposal, err = hp.BuildProposal(rs.QC.BlockHash, new(big.Int).SetUint64(hp.getPrepareSlot().Height+1))
		if err != nil {
			log.Warn("Build proposal error", "err", err)
		}
		isNeedBroadCast = true
	}
	msg := &types.Message{
		Dom:            crypto.DomainPropose,
		Content:        &types.ProposeBlock{Proposal: rs.Proposal},
		UsedViewNumber: rs.UsedViewNumber,
		QC:             rs.QC,
		ValIndex:       hp.Validators.CalcProposer(rs.UsedViewNumber),
	}
	// если поле подписи пустая
	if rs.Signature == nil {
		hp.Logger.Debug("Sig is nil")
		sig, err := hp.bls.Sign(msg, hp.SecretKey)
		if err != nil {
			hp.Logger.Warn("Sign error", "err", err)
			return
		}
		sigBytes, _ := sig.Compress()
		msg.Signature = make([]byte, len(sigBytes))
		copy(msg.Signature, sigBytes)
	}
	// кодирование сообщения
	payload, _ := rlp.EncodeToBytes(msg)
	// распространяем при необходимости
	if isNeedBroadCast {
		hp.Logger.Debug("Broadcast got proposal")
		hp.Broadcast(hp.Validators, payload)
		hp.Logger.Info("Sent new proposal", "block", rs.Proposal.Hash())
		return
	}
	hp.Logger.Debug("Or need send")
	// отправка конкретному узлу
	val := hp.Validators.IndexToVal[valIndex]
	hp.SendPeer(&val, payload)
	hp.Logger.Info("Sent high PREPARE or sync proposal", "block", rs.Proposal.Hash(), "view", rs.UsedViewNumber)
}
