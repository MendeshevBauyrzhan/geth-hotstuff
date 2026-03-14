package pacemaker

import (
	"context"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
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
	vote, ok := msg.Content.(types.Vote)
	if !ok {
		return
	}
	// проверка того что являемся ли мы лидером для раунда указанного в сообщения
	if hp.Validators.CalcProposer(msg.UsedViewNumber) != hp.Self {
		return
	}

	// слот к отправке
	var slotToSent *types.RoundSlot
	// отправка выравнивания PREPARE или синхронизации
	defer hp.sendProposal(slotToSent, msg.ValIndex)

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
	} else if lot == nil {
		return
	}

	// если этот валидатор голосовал в этом view то, отклоняем его голос
	if _, ok = lot.voted[msg.ValIndex]; ok {
		return
	}
	// проверка того что валидатор имеет право голосования относительно vote.PreviousViewNumber
	if (msg.UsedViewNumber-vote.PreviousViewNumber-1)%hp.reuseWindow != 0 {
		return
	}

	// если пришло сообщение переиспользования QC
	if vote.BlockHash == (common.Hash{}) {
		// проверка вхождения в окно переиспользования
		// проверка расширения PREPARE
		if msg.UsedViewNumber >= msg.QC.CurrentViewNumber && msg.UsedViewNumber <= msg.QC.CurrentViewNumber+hp.reuseWindow &&
			msg.QC.Expands(hp.getPrepareSlot()) {
			slotToSent = &types.RoundSlot{
				QC:             msg.QC,
				UsedViewNumber: msg.UsedViewNumber,
			}
		}
		return
	}
	// выравнивание PREPARE
	if msg.QC.Expands(hp.getPrecommitSlot()) {
		if vote.PreviousViewNumber < hp.getPrepareSlot().UsedViewNumber {
			// можем отправлять выравнивание
			slotToSent = hp.getPrepareSlot()
			return
		}
	}
	// случай синхронизации
	if next := hp.QCStorage.GetNextSlot(msg.QC.PreviousViewNumber); next != nil {
		// сравниваем слот next с msg
		if next.QC.IsSame(msg.QC) && vote.BlockHash == next.BlockHash {
			next = hp.QCStorage.GetNextSlot(next.UsedViewNumber)
			if next != nil {
				// если поле блока слота оказался nil
				if next.Proposal == nil {
					// значит от ниже чем PRE-COMMIT, и блок уже вставлен в блок-чейн а слота уже удалён
					// поэтому нужно прочитать блок из блок-чейна
					next.Proposal = hp.BlockChain.GetBlock(next.BlockHash, next.Height)
				}
				slotToSent = next
				return
			}
		}
	}

	// если голос нельзя было использовать для выравнивания PREPARE или синхронизации
	// значит обрабатываем как голос
	lot.lotMu.Lock()
	defer lot.lotMu.Unlock()
	qcb, ok := lot.votes[vote]
	// если QCBuilder ещё не был создан
	if !ok {
		// создаем QCBuilder
		qcb = NewQCBuilder(hp.Validators)
		lot.votes[vote] = qcb
	}
	// добавляем подпись в агрегат
	qcb.Add(msg)
	// помечаем что валидатор уже проголосовал
	lot.voted[msg.ValIndex] = struct{}{}
	// если кворум собран
	if qcb.Count == 2*hp.F()+1 {
		// формируем QC
		aggregate := qcb.GetQuorum()
		aggregate.PreviousViewNumber = vote.PreviousViewNumber
		aggregate.BlockHash = vote.BlockHash
		aggregate.CurrentViewNumber = msg.UsedViewNumber
		slotToSent = &types.RoundSlot{}
		slotToSent.QC = aggregate
		// если можем предложить блок для этого QC
		if !aggregate.Expands(hp.getPrepareSlot()) {
			slotToSent.UsedViewNumber = msg.UsedViewNumber
		} else {
			// если мы не можем предложить то отправляем следующим лидерам в пределах окна переиспользования
			for i := uint64(0); i < hp.reuseWindow; i++ {
				slotToSent.UsedViewNumber = msg.UsedViewNumber + i + 1
				hp.sendVote(slotToSent.UsedViewNumber, slotToSent)
			}
			slotToSent = nil
		}
		// прерываем ожидание если кворум был собран
		lot.cancel()
		return
	}
}

// sendProposal отправляет сообщение ProposeBlock
func (hp *HotStuffPacemaker) sendProposal(rs *types.RoundSlot, valIndex uint64) {
	// если передан пустой слот выходим
	if rs == nil {
		return
	}
	// необходима ли распространение
	isNeedBroadCast := false
	// если блок слота пуст
	if rs.Proposal == nil {
		// создаем блок
		rs.Proposal, _ = hp.BuildProposal(rs.QC.BlockHash)
		isNeedBroadCast = true
	}
	// формируем сообщение
	msg := &types.Message{
		Dom:            crypto.DomainPropose,
		Content:        rs.Proposal,
		UsedViewNumber: rs.UsedViewNumber,
		QC:             rs.QC,
		ValIndex:       valIndex,
	}
	// если поле подписи пустая
	if rs.Signature == nil {
		payload, _ := hp.bls.Sign(msg, hp.SecretKey)
		msg.Signature, _ = payload.Compress()
	}
	// кодирование сообщения
	payload, _ := rlp.EncodeToBytes(msg)
	// распространяем при необходимости
	if isNeedBroadCast {
		hp.Broadcast(hp.Validators, payload)
		hp.Logger.Info("Sent new proposal", "block", rs.Proposal.Hash())
		return
	}
	// отправка конкретному узлу
	val := hp.Validators.IndexToVal[valIndex]
	hp.SendPeer(&val, payload)
	hp.Logger.Info("Sent high PREPARE or sync proposal", "block", rs.Proposal.Hash(), "view", rs.UsedViewNumber)
}
