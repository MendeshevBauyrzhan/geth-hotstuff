package pacemaker

import (
	"context"
	"fmt"

	hotcommon "github.com/ethereum/go-ethereum/consensus/mhotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/db"
	"github.com/ethereum/go-ethereum/core/types"
)

// Start начало работы Pacemaker.
func (hp *HotStuffPacemaker) Start() error {
	// подписка
	hp.msgevent = hp.HotStuffEventMux.Subscribe([]byte{})

	// слоты фаз
	hp.setCommitSlot(hp.QCStorage.GetPhaseSlot(db.CommitViewKey))
	hp.setPrepareSlot(hp.QCStorage.GetPhaseSlot(db.PrepareViewKey))
	hp.setPrecommitSlot(hp.QCStorage.GetPhaseSlot(db.PrecommitViewKey))
	hp.setCurrentView(hp.prepareSlot.UsedViewNumber)

	// проверка того что блок указанный в commitSlot был вставлен в блок-чейн
	// (восстановление после аварийного завершения)
	lastProposal := hp.LastProposal()
	// если блок не соответствует по высоте или хэшу
	if lastProposal.Number().Uint64() != hp.commitSlot.Height || lastProposal.Hash() != hp.commitSlot.BlockHash {
		fmt.Println(lastProposal.Number().Uint64())
		fmt.Println(hp.commitSlot.Height)
		fmt.Println(lastProposal.Hash())
		fmt.Println(hp.commitSlot.BlockHash)
		return hotcommon.ErrInvalidChain
	}

	// получение копии StateDB для быстрой проверки двойных трат и валидности транзакций
	lastBlock := lastProposal.(*types.Block)
	precommitBlock := hp.BlockChain.GetBlockByNumber(hp.precommitSlot.Height)
	prepareBlock := hp.BlockChain.GetBlockByNumber(hp.prepareSlot.Height)
	// последнее состояние
	lastState, _, _ := hp.BlockChain.StateAt(lastBlock.Root())
	// состояние на PRE-COMMIT
	hp.precommitState = hp.ExecuteBlock(lastState, precommitBlock)
	// состояние на PREPARE
	hp.prepareState = hp.ExecuteBlock(hp.precommitState, prepareBlock)

	// установка курсора QCStorage
	hp.setReadState(hp.prepareSlot.UsedViewNumber, false)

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
		hp.Logger.Warn("Cannot close QC storage", err)
		return err
	}

	hp.Logger.Info("HotStuffPacemaker stopped!")

	return nil
}
