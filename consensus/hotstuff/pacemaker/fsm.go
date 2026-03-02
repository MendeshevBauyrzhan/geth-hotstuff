package pacemaker

import (
	"context"
	"time"

	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/db"
	hottypes "github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// Start начало работы Pacemaker.
func (c *HotStuffPacemaker) Start() error {
	// подписка на события
	c.subscribeEvents()

	// получение commitQCExtra
	c.commitQCExtra = c.qcStorage.GetSpecialQCExtra(db.CommitQCExtraViewKey)
	// получение prepareQCExtra
	c.prepareQCExtra = c.qcStorage.GetSpecialQCExtra(db.PrepareQCViewKey)
	c.currentView = c.prepareQCExtra.UsedViewNumber

	// предполагается что в блок-чейне есть как минимум есть
	// генезис блок (иначе клиент не запуститься), поэтому здесь
	// проверка не выполняется
	lastProposal := c.backend.LastProposal()
	if lastProposal.Number().Uint64() != c.commitQCExtra.Height || lastProposal.Hash() != c.commitQCExtra.BlockHash {
		return hotcommon.ErrInvalidChain
	}

	// получение State
	lastBlock := lastProposal.(*types.Block)
	precommitBlock := c.qcStorage.GetSpecialQCExtra(db.PrecommitQCViewKey).Proposal.(*types.Block)
	prepareBlock := c.qcStorage.GetSpecialQCExtra(db.PrepareQCViewKey).Proposal.(*types.Block)

	lastState, _, _ := c.backend.BlockChain.StateAt(lastBlock.Root())
	c.precommitState = c.backend.ExecuteBlock(lastState, precommitBlock)
	c.prepareState = c.backend.ExecuteBlock(c.precommitState, prepareBlock)
	// f <= 2
	if len(c.validators.IndexToVal) <= 7 {
		c.reuseWindow = 3
	} else {
		c.reuseWindow = 5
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
	c.msgevent = c.backend.HotstuffEventMux.Subscribe(
		// external msgevent
		hottypes.MessageEvent{},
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
			go c.handleMsg(event.Data.(hottypes.MessageEvent).Payload)
		}
	}
}

// loop цикл конечного автомата Pacemaker
func (c *HotStuffPacemaker) loop() {
	// Теперь мы должны в loop каждый раз смотреть следующий QC
	// и если он не расширяет ничего то запускать таймаут с ожиданием
	// голосовать и т.п

	for {
		select {
		case <-c.pacemakerCtx.Done():
			return
		default:
			// проверяем наличие прогресса
			qcExtra := c.qcStorage.GetNext(c.prepareQCExtra.UsedViewNumber)
			if qcExtra != nil {
				var newState *state.StateDB
				if qcExtra.QC.Expands(c.precommitQCExtra) {
					if newState := c.backend.ExecuteBlock(c.precommitState, qcExtra.Proposal.(*types.Block)); newState == nil {
						c.qcStorage.Remove(qcExtra.UsedViewNumber)
						continue
					}
					// не проходит проверку
					if err := c.qcStorage.Remove(c.prepareQCExtra.UsedViewNumber); err != nil {
						// логирование
					}
					// меняем prepareQC
					c.qcStorage.SetSpecialQCExtra(db.PrepareQCViewKey, qcExtra.UsedViewNumber)
					c.prepareState = newState
					c.setPrepareQC(qcExtra)
					c.currentView++
				} else if qcExtra.QC.Expands(c.prepareQCExtra) {
					if newState := c.backend.ExecuteBlock(c.prepareState, qcExtra.Proposal.(*types.Block)); newState == nil {
						c.qcStorage.Remove(qcExtra.UsedViewNumber)
						continue
					}
					// не проходит проверку
					// ротацию фаз
					c.qcStorage.PhaseShift(qcExtra.UsedViewNumber)
					c.precommitState = c.prepareState
					c.prepareState = newState

					oldCommit := c.commitQCExtra
					oldPreCommit := c.precommitQCExtra
					oldPrepareQC := c.prepareQCExtra
					// COMMIT <- PRE-COMMIT <- PREPARE <- view
					c.setPrepareQC(qcExtra)
					c.setPrecommitQC(oldPrepareQC)
					c.setLockedQC(oldPreCommit)

					c.backend.Commit(oldPreCommit.Proposal.(*types.Block), oldCommit.Height+1)
					oldPreCommit.Proposal = nil
					oldPreCommit.Height = c.commitQCExtra.Height + 1
					c.qcStorage.UpdateQCExtra(oldPreCommit)
					c.currentView++
				}
			}
			c.sendVote(c.currentView)
			c.currentView++
			c.timeChan = time.After(c.computeTimeout())
			select {
			// если проиcходит таймаут
			case <-c.timeChan:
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

// handleMsg обрабатывает полученное сообщение
func (c *HotStuffPacemaker) handleMsg(payload []byte) {
	// декодирование сообщения
	msg := new(hottypes.Message)
	if err := rlp.DecodeBytes(payload, msg); err != nil {
		return
	}
	// дешевые домен специфичные проверки вынесены наверх
	// вычисляем лидера раунда
	// проверка того что узел отправивший сообщение находиться в списке валидаторов
	if c.validators.GetByIndex(msg.ValIndex) == nil {
		return
	}

	// проверяем саму подпись
	verify, err := c.bls.Verify(msg, msg.Signature, c.validators.GetByIndex(msg.UsedViewNumber))
	if err != nil || !verify {
		return
	}
	// проверяем агрегат
	// проверка агрегата для QC на генезис блоке не выполняется
	verify, err = c.VerifyQC(msg.QC)
	if err != nil {
		return
	}
	if msg.QC.CurrentViewNumber != 0 && !verify {
		return
	}

	// выполняем действия в соответствии с типом сообщения
	switch msg.Dom {
	case crypto.DomainPropose:
		if c.validators.CalcProposer(msg.UsedViewNumber) != msg.ValIndex {
			return
		}
		// извлекаем блок из сообщения
		proposal, ok := msg.Content.(hottypes.Proposal)
		if !ok {
			return
		}
		hash := proposal.Hash()
		// верификация блока
		if err = c.backend.Verify(proposal); err != nil {
			return
		}
		// проверка того что b.justify.node == b.parent (One-Chain rule)
		if proposal.(*types.Block).ParentHash() != msg.QC.BlockHash {
			return
		}

		qcExtra := &hottypes.RoundSlot{
			QC:             msg.QC,
			BlockHash:      hash,
			Proposal:       proposal,
			UsedViewNumber: msg.UsedViewNumber,
			Signature:      msg.Signature,
		}
		if qcExtra.Cmp(c.getPrepareQC()) == 1 {
			return
		}
		if err = c.qcStorage.SaveQC(qcExtra); err != nil {
			return
		}
		if qcExtra.QC.Expands(c.getPrecommitQC()) || qcExtra.QC.Expands(c.getPrepareQC()) {
			// Если таймер активен и нет отправки
			select {
			case <-c.timeChan:
			case <-c.roundCh:
			default:
				c.roundCh <- struct{}{}
			}
		}
	case crypto.DomainVote:
		c.ProcessVote(msg)
	}
}
