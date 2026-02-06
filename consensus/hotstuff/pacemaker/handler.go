package pacemaker

import (
	"math/big"

	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// timeoutEvent событие тайм-аута раунда
type timeoutEvent struct{}

// Start начало работы Pacemaker.
func (c *HotStuffPacemaker) Start() error {
	/*
		// переменные конечного автомата
			currentView *hottypes.View
			lockedQC    hottypes.QC
			highQC      hottypes.QC
			qcMu        sync.Mutex
			bls         crypto.BLS

			// контекст Pacemaker
			pacemakerCtx context.Context
			// функция отмены контекста
			pacemakerCancel context.CancelFunc
	*/

	// подписка на события
	c.subscribeEvents()

	c.highQC = c.qcchain.GetLastQC()

	go c.handleEvents()
	go c.loop()

	return nil
}

// Stop конец работы Pacemaker.
func (c *HotStuffPacemaker) Stop() error {
	// остановка таймера
	c.stopTimer()
	// отписываемся от событий
	c.unsubscribeEvents()
	// ждём оканчания горутин
	c.handlerWg.Wait()
	return nil
}

// subscribeEvents подписка на события отправляемые клиентом
func (c *HotStuffPacemaker) subscribeEvents() {
	// подписка на события сообщений
	c.msgevent = c.backend.EventMux().Subscribe(
		// external msgevent
		types.MessageEvent{},
	)
	// подписка на таймерное событие
	c.timeoutSub = c.backend.EventMux().Subscribe(
		timeoutEvent{},
	)
	// подписка на событие финализации блока
	c.finalCommittedSub = c.backend.EventMux().Subscribe(
		types.FinalCommittedEvent{},
	)
}

// unsubscribeEvents отписывается от событий на которые ранее были подписаны.
func (c *HotStuffPacemaker) unsubscribeEvents() {
	c.msgevent.Unsubscribe()
	c.timeoutSub.Unsubscribe()
	c.finalCommittedSub.Unsubscribe()
}

// handleEvents запускается в начале работы Pacemaker и отслеживает события в горутине
func (c *HotStuffPacemaker) handleEvents() {
	// очищение состояния
	defer func() {
		c.current = nil
		c.handlerWg.Done()
	}()

	// прием событий в цикле
	for {
		select {
		// если пришло сообщение
		case event, ok := <-c.msgevent.Chan():
			if !ok {
				return
			}
			go c.handleMsg(event.Data.(types.MessageEvent).Payload)
		// если пришел сигнал таймаута
		case _, ok := <-c.timeoutSub.Chan():
			if !ok {
				return
			}
			c.handleTimeoutMsg()
		// если пришло событие о финализации раунда
		case _, ok := <-c.finalCommittedSub.Chan():
			if !ok {
				return
			}
			c.handleFinalCommitted()
		}
	}
}

// handleMsg обрабатывает полученное сообщение
func (c *HotStuffPacemaker) handleMsg(payload []byte) {
	logger := c.logger.New()

	// декодирование сообщения
	msg := new(types.Message)
	if err := rlp.DecodeBytes(payload, msg); err != nil {
		logger.Error("Failed to decode message", "err", err)
		return
	}
	// проверка домена сообщения
	if msg.Dom.ToDst() == "" {
		return
	}
	// проверка того что узел отправивший сообщение находиться в списке валидаторов
	if _, ok := c.validators.In(msg.Validator); !ok {
		logger.Error("Invalid address in message", "msg", msg)
		return
	}
	// проверяем то что представление сообщения больше чем highQC.viewNumber
	if c.getHighQC().View.Round <= msg.View.Round {
		return
	}
	// проверяем саму подпись
	verify, err := c.bls.Verify(msg, msg.Signature, &msg.Validator.PublicKey)
	if err != nil {
		logger.Error("Failed to verify signature", "err", err)
		return
	}
	if !verify {
		logger.Error("Invalid signature", "err", err)
		return
	}
	// проверяем агрегат
	// извлечение публичных ключей
	pks := make([]crypto.Key, 0, (c.validators.Size()-1)/2)
	for _, val := range c.validators {
		pks = append(pks, &val.PublicKey)
	}
	if ok, _ := c.bls.AggregateVerify(msg.Justify, msg.Justify.Sig, pks...); !ok {
		return
	}
	// выполняем действия в соответствии с типом сообщения
	switch msg.Dom {
	case crypto.DomainPropose:
		// проверяем то что отправитель является валидатором раунда
		if c.validators.CalcProposer(msg.View.Round) != *msg.Validator {
			return
		}
		// извлекаем блок из сообщения
		proposal := msg.Msg.(types.Proposal)
		// сравниваем высоту блока с высотой представления
		if new(big.Int).SetUint64(msg.View.Sequence) != proposal.Number() {
			return
		}
		// верификация блока
		if _, err = c.backend.Verify(proposal); err != nil {
			return
		}
		// добавляем блок и сертификат кворума в QCChain
		// (сертификат кворума указывает на прошлый блок)
		c.qcchain.AddQC(msg.View.Round, &types.QCExtra{
			QC:       msg.Justify,
			Proposal: proposal,
		})
	case crypto.DomainVote:
		// проверяем являемся ли мы лидером в данном раунде
		if c.validators.CalcProposer(msg.View.Round) != c.backend.Self {
			return
		}
		// проверяем есть ли у нас право участия в раунде консенсуса
		// для этого проверяем то что highQC находиться на на 1 раунд ниже
		// чем раунд сообщения
		if c.getHighQC().View.Round == msg.View.Round-1 {

		}
	}
}

// handleTimeoutMsg обрабатывает полученный сигнал таймаута
func (c *HotStuffPacemaker) handleTimeoutMsg() {
	// TODO: impelement me
}

// handleFinalCommitted обрабатывает событие финализации раунда
func (c *HotStuffPacemaker) handleFinalCommitted() error {
	// TODO: implement me
	return nil
}
