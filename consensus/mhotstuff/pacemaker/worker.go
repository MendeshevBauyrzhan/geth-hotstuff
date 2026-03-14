package pacemaker

import (
	"context"

	hotcommon "github.com/ethereum/go-ethereum/consensus/mhotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/db"
	hottypes "github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/log"
)

// Start начало работы Pacemaker.
func (hp *HotStuffPacemaker) Start() error {
	// подписка
	hp.msgevent = hp.HotStuffEventMux.Subscribe(hottypes.MessageEvent{})

	// слоты фаз
	hp.setCommitSlot(hp.QCStorage.GetPhaseSlot(db.CommitQCExtraViewKey))
	hp.setPrepareSlot(hp.QCStorage.GetPhaseSlot(db.PrepareQCViewKey))
	hp.setPrecommitSlot(hp.QCStorage.GetPhaseSlot(db.PrecommitQCViewKey))
	hp.setCurrentView(hp.prepareSlot.UsedViewNumber)

	// проверка того что блок указанный в commitSlot был вставлен в блок-чейн
	// (восстановление после аварийного завершения)
	lastProposal := hp.LastProposal()
	// если блок не соответствует по высоте или хэшу
	if lastProposal.Number().Uint64() != hp.commitSlot.Height || lastProposal.Hash() != hp.commitSlot.BlockHash {
		hp.Logger.Crit("Invalid Chain!")
		return hotcommon.ErrInvalidChain
	}

	// получение копии StateDB для быстрой проверки двойных трат и валидности транзакций
	lastBlock := lastProposal.(*types.Block)
	precommitBlock := hp.QCStorage.GetPhaseSlot(db.PrecommitQCViewKey).Proposal.(*types.Block)
	prepareBlock := hp.QCStorage.GetPhaseSlot(db.PrepareQCViewKey).Proposal.(*types.Block)
	// последнее состояние
	lastState, _, _ := hp.BlockChain.StateAt(lastBlock.Root())
	// состояние на PRE-COMMIT
	hp.precommitState = hp.ExecuteBlock(lastState, precommitBlock)
	// состояние на PREPARE
	hp.prepareState = hp.ExecuteBlock(hp.precommitState, prepareBlock)

	// адаптивный reuseWindow
	if len(hp.Validators.IndexToVal) <= 7 {
		hp.reuseWindow = 3
	} else {
		hp.reuseWindow = 5
	}

	hp.wg.Add(2)
	// создание контекста, добавление задач в группу ожидания
	hp.pacemakerCtx, hp.pacemakerCancel = context.WithCancel(context.Background())

	// запуск обработчика событий
	go func() {
		defer hp.wg.Done()
		hp.handleEvents()
	}()

	// запуск цикла конечного автомата
	go func() {
		defer hp.wg.Done()
		hp.loop()
	}()

	hp.Logger.Info("Started HotStuffPacemaker successfully!")

	return nil
}

// Stop конец работы Pacemaker.
func (hp *HotStuffPacemaker) Stop() error {
	// отписываемся от событий
	hp.pacemakerCancel()
	hp.wg.Wait()
	hp.msgevent.Unsubscribe()

	err := hp.QCStorage.Close()
	if err != nil {
		log.Warn("Cannot close QC storage", err)
		return err
	}

	hp.Logger.Info("HotStuffPacemaker stopped!")

	return nil
}
