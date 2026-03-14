package pacemaker

import (
	"time"

	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/db"
	hottypes "github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/rlp"
	blst "github.com/supranational/blst/bindings/go"
)

// handleEvents обрабатывает полученное событие сообщения.
func (hp *HotStuffPacemaker) handleEvents() {
	for {
		select {
		case <-hp.pacemakerCtx.Done():
			return
		case event, ok := <-hp.msgevent.Chan():
			if !ok {
				return
			}
			// вызов обработчика
			go hp.handleMsg(event.Data.(hottypes.MessageEvent).Payload)
		}
	}
}

// loop основной цикл работы Pacemaker.
func (hp *HotStuffPacemaker) loop() {
	for {
		select {
		case <-hp.pacemakerCtx.Done():
			return
		default:
			// получение следующего от PREPARE слота
			slot := hp.QCStorage.GetNextSlot(hp.prepareSlot.UsedViewNumber)
			// если слот есть
			if slot != nil {
				// если слот расширяет PRE-COMMIT
				if slot.QC.Expands(hp.precommitSlot) {
					hp.onPrecommitExpansion(slot)
				} else if slot.QC.Expands(hp.prepareSlot) {
					hp.onPrepareExpansion(slot)
				}
			}
			// голосуем за текущий view
			hp.sendVote(hp.currentView, hp.prepareSlot)
			// увеличиваем текущий view
			hp.setCurrentView(hp.currentView + hp.reuseWindow + 1)
			// запускаем таймер и ждем прогресса
			hp.timeChan = time.After(hp.computeTimeout())
			select {
			case <-hp.timeChan:
				// увеличиваем количество таймаутов
				hp.timeoutCount++
				break
			case <-hp.roundCh:
				// сбрасываем счётчик таймаутов
				hp.timeoutCount = 0
				break
			}
		}
	}
}

// TryProgressState применяет блок к состоянию. Если не получилось применить блок то, слот удаляется из БД.
func (hp *HotStuffPacemaker) TryProgressState(state *state.StateDB, rs *hottypes.RoundSlot) (*state.StateDB, error) {
	// применяем блок
	newState := hp.ExecuteBlock(state, rs.Proposal.(*types.Block))
	// если не получилось применить (двойные траты, не валидные транзакции)
	if newState == nil {
		err := hp.QCStorage.Remove(rs.UsedViewNumber)
		hp.Logger.Info("Double spend or invalid Tx", "block", rs.Proposal.Hash())
		return nil, err
	}
	// возвращает новое состояние
	return newState, nil
}

// onPrecommitExpansion вызывается при получении слота который расширяет PRE-COMMIT
func (hp *HotStuffPacemaker) onPrecommitExpansion(rs *hottypes.RoundSlot) error {
	// проверка блока
	newState, err := hp.TryProgressState(hp.prepareState, rs)
	if err != nil {
		return err
	}
	// slot становиться новым PREPARE
	if err = hp.QCStorage.SetPhase(db.PrepareQCViewKey, rs.UsedViewNumber); err != nil {
		panic("Set phase error! DB has been corrupted!")
		return err
	}
	hp.prepareState = newState
	hp.setPrepareSlot(rs)
	hp.setCurrentView(hp.currentView + rs.UsedViewNumber + 1)
	log.Info("New PREPARE", "block", rs.Proposal.Hash())

	return nil
}

// onPrepareExpansion вызывается при получении слота который расширяет PREPARE
func (hp *HotStuffPacemaker) onPrepareExpansion(rs *hottypes.RoundSlot) error {
	// проверка блока
	newState, err := hp.TryProgressState(hp.prepareState, rs)
	if err != nil {
		return err
	}

	// коммит блока
	err = hp.Commit(hp.prepareSlot.Proposal.(*types.Block),
		hp.prepareSlot.QC.BlockHash,
		hp.commitSlot.Height+1)
	if err != nil {
		panic("Insertion Error! DB has been corrupted!")
	}

	// отправка метрик
	elapsed := time.Since(hp.metrics.lastCommitTime)
	hp.metrics.CommitTime.Update(int64(elapsed))
	hp.metrics.lastCommitTime = time.Now()

	// обновляем слот после вставки
	hp.precommitSlot.Proposal = nil
	hp.precommitSlot.Height = hp.commitSlot.Height + 1
	if err = hp.QCStorage.UpdateSlot(hp.precommitSlot); err != nil {
		panic("Update Error! DB has been corrupted!")
	}

	// ротация фаз
	if err = hp.QCStorage.PhaseShift(rs.UsedViewNumber); err != nil {
		panic("Phase Shift Error! DB has been corrupted!")
	}
	hp.precommitState = hp.prepareState
	hp.prepareState = newState

	oldPrepare := hp.prepareSlot
	oldPreCommit := hp.precommitSlot
	hp.setPrepareSlot(rs)
	hp.setPrecommitSlot(oldPrepare)
	hp.setCommitSlot(oldPreCommit)

	hp.setCurrentView(hp.currentView + rs.UsedViewNumber + 1)

	log.Info("Phase shifting", "block", rs.Proposal.Hash())

	return nil
}

// handleMsg обрабатывает полученное сообщение.
func (hp *HotStuffPacemaker) handleMsg(payload []byte) {
	// декодирование сообщения
	msg := new(hottypes.Message)
	if err := rlp.DecodeBytes(payload, msg); err != nil {
		hp.Logger.Warn("Failed to decode message", "err", err)
		return
	}
	// проверка наличия валидатора в списке валидаторов
	if hp.Validators.GetByIndex(msg.ValIndex) == nil {
		hp.Logger.Warn("Unknown validator", "index", msg.ValIndex)
		return
	}

	// проверка подписи
	sig := &crypto.P2Affine{new(blst.P2Affine)}
	sig.Uncompress(msg.Signature)
	verify, err := hp.bls.Verify(msg, sig, hp.Validators.GetByIndex(msg.UsedViewNumber))
	if err != nil || !verify {
		log.Warn("Invalid signature", "err", err, "msg", msg)
		return
	}
	// проверка агрегата
	verify, err = hp.VerifyQC(msg.QC)
	if err != nil && !verify {
		log.Warn("QC verification error", "err", err, "msg", msg)
		return
	}

	// выполняем действия в соответствии с типом сообщения
	switch msg.Dom {
	// для сообщения ProposeBlock
	case crypto.DomainPropose:
		// если отправитель не является лидером раунда
		if hp.Validators.CalcProposer(msg.UsedViewNumber) != msg.ValIndex {
			return
		}
		// извлекаем блок из сообщения
		proposal, ok := msg.Content.(hottypes.Proposal)
		if !ok {
			return
		}
		// хэш блока
		hash := proposal.Hash()
		// верификация блока
		if err = hp.Verify(proposal); err != nil {
			return
		}
		// проверка того что b.justify.node == b.parent (One-Chain rule)
		if proposal.(*types.Block).ParentHash() != msg.QC.BlockHash {
			return
		}

		slot := &hottypes.RoundSlot{
			QC:             msg.QC,
			BlockHash:      hash,
			Proposal:       proposal,
			UsedViewNumber: msg.UsedViewNumber,
			Signature:      msg.Signature,
		}
		// если полученный слот находиться ниже PREPARE
		if slot.UsedViewNumber <= hp.getPrepareSlot().UsedViewNumber {
			return
		}
		// сохраняем слот
		if err = hp.QCStorage.SaveSlot(slot); err != nil {
			return
		}
		// если слот создает прогресс (расширяет  PREPARE или PRE-COMMIT)
		if slot.QC.Expands(hp.getPrecommitSlot()) || slot.QC.Expands(hp.getPrepareSlot()) {
			// отправляем прерывание
			select {
			case hp.roundCh <- struct{}{}:
			default:
			}
		}
	case crypto.DomainVote:
		// если сообщения типа Vote, обрабатываем голос
		hp.ProcessVote(msg)
	}
}
