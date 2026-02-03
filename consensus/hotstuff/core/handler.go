package core

import (
	"math/big"

	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// timeoutEvent событие тайм-аута раунда
type timeoutEvent struct{}

// Start начало работы Pacemaker.
func (c *HotStuffPacemaker) Start() error {
	// подписка на события
	c.subscribeEvents()
	// добавляем в группу ожидания одну задачу
	c.handlerWg.Add(1)
	go c.handleEvents()
	// непосредественное начало работы Pacemaker
	c.startPacemaker()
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

// subscribeEvents ядро подписывается на внутренние и внешние события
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
	// подписка на событие финализации раунда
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
			c.handleMsg(event.Data.(types.MessageEvent).Payload)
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
	if _, ok := c.valSet.In(msg.Validator); !ok {
		logger.Error("Invalid address in message", "msg", msg)
		return
	}
	// проверяем то что представление сообщения больше чем highQC.viewNumber
	if c.highQC.View.Round <= msg.View.Round {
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
	pks := make([]crypto.Key, 0, (c.valSet.Size()-1)/2)
	for _, val := range c.valSet {
		pks = append(pks, &val.PublicKey)
	}
	if ok, _ := c.bls.AggregateVerify(msg.Justify, msg.Justify.Sig, pks...); !ok {
		return
	}
	// выполняем действия в соответствии с типом сообщения
	switch msg.Dom {
		case crypto.DomainPropose:
			// проверяем то что отправитель является валидатором раунда
			if c.valSet.CalcProposer(msg.View.Round) != *msg.Validator {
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

		case crypto.DomainVote:
			// проверяем являемся ли мы лидером в данном раунде
			if c.valSet.CalcProposer(msg.View.Round) != c.backend.Self {
				return
			}
			// проверяем ждем ли мы сообщения vote

		}
	}
}

// handleTimeoutMsg обрабатывает полученный сигнал таймаута
func (c *HotStuffPacemaker) handleTimeoutMsg() {
	logger := c.logger.New()
	logger.Trace("Received a timeout message")
	c.current.Proposal = nil
}

// handleFinalCommitted обрабатывает событие финализации раунда
func (c *HotStuffPacemaker) handleFinalCommitted() error {
	logger := c.logger.New()
	logger.Trace("Received a final committed proposal")
	return nil
}
