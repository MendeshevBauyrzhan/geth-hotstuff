package pacemaker

import (
	"fmt"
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
			go hp.handleMsg(event.Data.([]byte))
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
			var slot *hottypes.RoundSlot
			lastView, isProgress := hp.getReadState()
			if isProgress {
				slot, _ = hp.QCStorage.GetSlot(lastView)
			} else {
				slot = hp.QCStorage.GetNextSlot(lastView)
			}

			// если слот есть
			if slot != nil {
				hp.setReadState(slot.UsedViewNumber, false)
				// если слот расширяет PRE-COMMIT
				if slot.QC.Expands(hp.prepareSlot) {
					hp.onPrepareExpansion(slot)
				} else if slot.QC.Expands(hp.precommitSlot) {
					hp.onPrecommitExpansion(slot)
				}
			}
			hp.setCurrentView(hp.currentView + 1)
			// голосуем за следующий view
			err := hp.sendVote(hp.currentView, hp.prepareSlot)
			if err != nil {
				fmt.Println("fail to send vote:", err)
			}
			// увеличиваем текущий view
			hp.Logger.Debug("new view: ", hp.currentView)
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
	// проверка высоты блока
	if rs.Height != hp.precommitSlot.Height+1 {
		// удаляем слот
		if err := hp.QCStorage.Remove(rs.UsedViewNumber); err != nil {
			panic(err)
		}
		return nil
	}
	// проверка блока
	newState, err := hp.TryProgressState(hp.precommitState, rs)
	if err != nil {
		return err
	}
	// удаляем старый PREPARE
	if err = hp.QCStorage.Remove(hp.prepareSlot.UsedViewNumber); err != nil {
		panic(err)
	}
	// slot становиться новым PREPARE
	if err = hp.QCStorage.SetPhase(db.PrepareViewKey, rs.UsedViewNumber); err != nil {
		panic("Set phase error! DB has been corrupted!")
	}
	hp.precommitState = newState
	hp.setPrepareSlot(rs)
	log.Info("New PREPARE", "block", rs.Proposal.Hash())
	return nil
}

// onPrepareExpansion вызывается при получении слота который расширяет PREPARE
func (hp *HotStuffPacemaker) onPrepareExpansion(rs *hottypes.RoundSlot) error {
	// проверка высоты блока
	if rs.Height != hp.prepareSlot.Height+1 {
		// удаляем слот
		if err := hp.QCStorage.Remove(rs.UsedViewNumber); err != nil {
			panic(err)
		}
		return nil
	}
	// проверка блока
	newState, err := hp.TryProgressState(hp.prepareState, rs)
	if err != nil {
		return err
	}

	// удаление всех лишних слотов между PREPARE и rs
	if err = hp.QCStorage.RemoveBetween(hp.prepareSlot.UsedViewNumber, rs.UsedViewNumber); err != nil {
		hp.Logger.Warn("Cannot remove between elements", hp.prepareSlot.UsedViewNumber)
		return err
	}

	// для генезис блока который не требует коммита
	if hp.prepareSlot.Proposal != nil {
		// коммит блока
		err = hp.Commit(hp.prepareSlot.Proposal.(*types.Block))
		if err != nil {
			panic("Insertion Error! DB has been corrupted!")
		}

		// обновляем слот после вставки
		hp.prepareSlot.Proposal = nil
		if err = hp.QCStorage.UpdateSlot(hp.precommitSlot); err != nil {
			panic("Update Error! DB has been corrupted!")
		}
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

	hp.setCurrentView(hp.precommitSlot.UsedViewNumber)

	log.Info("Phase shifting", rs.Proposal.Hash().Hex())

	return nil
}

// handleMsg обрабатывает полученное сообщение.
func (hp *HotStuffPacemaker) handleMsg(payload []byte) {
	// декодирование сообщения
	msg := new(hottypes.Message)
	msg.QC = hottypes.NewQC(hp.F())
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
	verify, err := hp.bls.Verify(msg, sig, &hp.Validators.GetByIndex(msg.ValIndex).PublicKey)
	if err != nil || !verify {
		hp.Logger.Warn("Invalid signature", "err", err, "msg", msg)
		return
	}

	// выполняем действия в соответствии с типом сообщения
	switch msg.Dom {
	// для сообщения ProposeBlock
	case crypto.DomainPropose:
		hp.Logger.Debug("Got Propose Block!")
		// проверка агрегата
		verify, err = hp.VerifyQC(msg.QC)
		if err != nil || !verify {
			hp.Logger.Warn("QC verification error", "err", err, "msg", msg)
			return
		}
		// если отправитель не является лидером раунда
		if hp.Validators.CalcProposer(msg.UsedViewNumber) != msg.ValIndex {
			log.Warn("Not lieder!")
			return
		}
		// извлекаем блок из сообщения
		proposeBlock, ok := msg.Content.(*hottypes.ProposeBlock)
		if !ok {
			log.Warn("Cannot cast to proposal!")
			return
		}
		proposal := proposeBlock.Proposal
		// хэш блока
		hash := proposal.Hash()
		// верификация блока
		if err = hp.Verify(proposal); err != nil {
			log.Warn("Verify block error!", "err", err)
			return
		}
		// проверка того что b.justify.node == b.parent (One-Chain rule)
		if (proposal).(*types.Block).ParentHash() != msg.QC.BlockHash {
			log.Warn("One chain not correct!", "err", err)
			return
		}
		slot := &hottypes.RoundSlot{
			QC:             msg.QC,
			BlockHash:      hash,
			Proposal:       proposal,
			UsedViewNumber: msg.UsedViewNumber,
			Signature:      msg.Signature,
			Height:         proposal.Number().Uint64(),
		}
		// если полученный слот находиться ниже PREPARE
		if slot.UsedViewNumber <= hp.getPrepareSlot().UsedViewNumber {
			return
		}
		// сохраняем слот
		if err = hp.QCStorage.SaveSlot(slot); err != nil {
			return
		}
		hp.Logger.Debug("Saved Slot!")
		// если слот создает прогресс (расширяет  PREPARE или PRE-COMMIT)
		if slot.QC.Expands(hp.getPrecommitSlot()) || slot.QC.Expands(hp.getPrepareSlot()) {
			hp.setReadState(slot.UsedViewNumber, true)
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
