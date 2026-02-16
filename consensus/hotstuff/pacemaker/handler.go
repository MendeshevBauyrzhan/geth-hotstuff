package pacemaker

import (
	"context"
	"time"

	"github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// Start начало работы Pacemaker.
func (c *HotStuffPacemaker) Start() error {
	// подписка на события
	c.subscribeEvents()
	c.qcStorage.SetLockedQCfn = c.setLockedQC

	// проверка того что блок lockedQC был закомичен
	lastLockedQC := c.qcStorage.GetLockedQC()
	// проверка того что
	c.lockedQC = lastLockedQC
	c.genericQC = lastLockedQC
	c.currentView.Store(lastLockedQC.ViewNumber)
	checkQCExtra, err := c.qcStorage.GetQCExtra(lastLockedQC.QC.ViewNumber)
	if err != nil {
		return err
	}
	hashBlock := c.backend.Chain.GetHeaderByNumber(checkQCExtra.Height).Hash()
	if checkQCExtra.Hash != hashBlock {
		return common.ErrInvalidChain
	}
	c.wg.Add(2)

	// создание контекста, добавление задач в группу ожидания
	c.pacemakerCtx, c.pacemakerCancel = context.WithCancel(context.Background())

	// запуск обработчика событий
	go func() {
		defer c.wg.Done()
		c.handleEvents()
	}()

	// запуск цикла конечного автомата
	go func() {
		defer c.wg.Done()
		c.loop()
	}()

	return nil
}

// Stop конец работы Pacemaker.
func (c *HotStuffPacemaker) Stop() error {
	// отписываемся от событий
	c.pacemakerCancel()
	c.wg.Wait()
	c.unsubscribeEvents()
	return nil
}

// subscribeEvents подписка на события отправляемые клиентом
func (c *HotStuffPacemaker) subscribeEvents() {
	// подписка на события сообщений
	c.msgevent = c.backend.EventMux().Subscribe(
		// external msgevent
		types.MessageEvent{},
	)
	// подписка на событие финализации блока
	c.finalCommittedSub = c.backend.EventMux().Subscribe(
		types.FinalCommittedEvent{},
	)
}

// unsubscribeEvents отписывается от событий на которые ранее были подписаны.
func (c *HotStuffPacemaker) unsubscribeEvents() {
	c.msgevent.Unsubscribe()
	c.finalCommittedSub.Unsubscribe()
}

/////////////////////////////////////////////////////////////////////////

// handleEvents запускается в начале работы Pacemaker и отслеживает события в горутине
func (c *HotStuffPacemaker) handleEvents() {
	// прием событий в цикле
	for {
		select {
		case <-c.pacemakerCtx.Done():
			return
		// если пришло сообщение
		case event, ok := <-c.msgevent.Chan():
			if !ok {
				return
			}
			go c.handleMsg(event.Data.(types.MessageEvent).Payload)
		}
	}
}

// loop цикл конечного автомата Pacemaker
func (c *HotStuffPacemaker) loop() {
	for {
		select {
		case <-c.pacemakerCtx.Done():
			return
		default:
			c.timeChan = time.After(c.computeTimeout())
			if c.validators.CalcProposer(c.currentView.Load()) == c.backend.Self {
				go c.loopLeader(c.timeChan)
			}
			select {
			// если проиcходит таймаут
			case <-c.timeChan:
				c.currentView.Store(c.currentView.Load() + 1)
				// [32]byte{} здесь специально мы запрашиваем у нового лидера синхронизацию
				if err := c.sendVote(c.currentView.Load(), c.getGenericQC().QC, [32]byte{}); err != nil {
					return
				}
				c.timeoutCount++
				break
			case <-c.roundCh:
				if c.timeoutCount != 0 {
					c.timeoutCount = 0
				}
				break
			}
		}
	}
}

func (c *HotStuffPacemaker) isTimerActive() bool {
	select {
	case <-c.timeChan:
		return false
	default:
		return true
	}
}

func (c *HotStuffPacemaker) loopLeader(tch <-chan time.Time) {
	// НЕ ЗАБЫТЬ: обнуление прошлого, создание нового QCBuilder
}

// handleMsg обрабатывает полученное сообщение
func (c *HotStuffPacemaker) handleMsg(payload []byte) {
	// декодирование сообщения
	msg := new(types.Message)
	if err := rlp.DecodeBytes(payload, msg); err != nil {
		return
	}
	// дешевые домен специфичные проверки вынесены наверх
	// вычисляем лидера раунда
	liderIndex := c.validators.CalcProposer(msg.ViewNumber)
	switch msg.Dom {
	case crypto.DomainPropose:
		if msg.ViewNumber <= c.getLockedQC().ViewNumber {
			return
		}
		// проверяем то что отправитель является валидатором раунда
		if liderIndex != msg.ValIndex {
			return
		}
		// проверка того что msg.Justify.ViewNumber < msg.ViewNumber
		// msg.Justify.ViewNumber > lockedQCExtra.QC.viewNumber
		if !(msg.Justify.ViewNumber < msg.ViewNumber && msg.Justify.ViewNumber > c.getLockedQC().QC.ViewNumber) {
		}
	case crypto.DomainVote:
		// являемся ли мы лидером для раунда указанного сообщения
		if liderIndex != c.backend.Self {
			return
		}
	default:
		return
	}

	// проверка того что узел отправивший сообщение находиться в списке валидаторов
	if c.validators.GetByIndex(msg.ValIndex) == nil {
		return
	}
	// проверяем саму подпись
	verify, err := c.bls.Verify(msg, msg.Signature, c.validators.GetByIndex(msg.ViewNumber))
	if err != nil {
		return
	}
	if !verify {
		return
	}
	// проверяем агрегат
	// проверка агрегата для QC на генезис блоке не выполняется
	verify, err = c.VerifyQC(msg.Justify)
	if err != nil {
		return
	}
	if msg.Justify.ViewNumber != 0 && !verify {
		return
	}

	// выполняем действия в соответствии с типом сообщения
	switch msg.Dom {
	case crypto.DomainPropose:
		// извлекаем блок из сообщения
		proposal := msg.Msg.(types.Proposal)
		hash := proposal.Hash()
		// верификация блока
		if _, err = c.backend.Verify(proposal); err != nil {
			return
		}
		// проверка того что b.justify.node == b.parent (One-Chain rule)
		if proposal.(*ethtypes.Block).ParentHash() != msg.Justify.PreviousBlockHash {
			return
		}

		end := &types.QCExtra{
			QC:         msg.Justify,
			Hash:       hash,
			Proposal:   proposal,
			ViewNumber: msg.ViewNumber,
		}

		if end.QC.ViewNumber == c.getLockedQC().ViewNumber && end.QC.PreviousBlockHash == c.getLockedQC().Hash {
			c.onLockedQCExtraExpansion(end)
			return
		}

		if err = c.qcStorage.SaveQC(end); err != nil {
			return
		}
		middle, _ := c.qcStorage.GetQCExtra(end.QC.ViewNumber)
		if middle == nil && end.QC.PreviousBlockHash != middle.Hash {
			return
		}
		first, _ := c.qcStorage.GetQCExtra(middle.QC.ViewNumber)
		if first == nil && middle.QC.PreviousBlockHash != first.Hash {
			return
		}
		if first.ViewNumber == c.getLockedQC().ViewNumber {
			c.setLockedQC(middle)
			c.setGenericQC(middle)
			c.currentView.Store(middle.ViewNumber)
			c.backend.Commit(middle.Proposal, c.getLockedQC().Height+1)
			c.onLockedQCExtraExpansion(end)
			c.qcStorage.SetLockedQC(middle.ViewNumber)
			middle.Height = c.lockedQC.Height + 1
			middle.Proposal = nil
			c.qcStorage.UpdateQCExtra(middle)
			c.qcStorage.RemoveAt(first, middle)
		}
	case crypto.DomainVote:
		// если приходят голоса за текущий раунд
		if msg.ViewNumber == c.currentView.Load() {
			// то необходимо собирать голоса
			// предполагается что создание нового qcbuilder
			// происходит в прошлом лидерстве
		}
	}
}

func (c *HotStuffPacemaker) onLockedQCExtraExpansion(qc *types.QCExtra) {
	// проверка двойных трат
	if err := c.backend.CheckDoubleSpend(qc.Proposal); err != nil {
		return
	}
	if err := c.sendVote(qc.ViewNumber+1, qc.QC, qc.Hash); err != nil {
		return
	}
	if c.isTimerActive() && c.getGenericQC().ViewNumber == c.getLockedQC().ViewNumber {
		c.roundCh <- struct{}{}
	}
	if qc.ViewNumber > c.getGenericQC().ViewNumber {
		c.setGenericQC(qc)
		c.currentView.Store(qc.ViewNumber)
	}
}
