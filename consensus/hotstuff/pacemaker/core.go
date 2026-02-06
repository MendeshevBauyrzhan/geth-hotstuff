package pacemaker

import (
	"context"
	"sync"

	"github.com/ethereum/go-ethereum/consensus/hotstuff/backend"
	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	hottypes "github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/event"
	"github.com/ethereum/go-ethereum/log"
)

// HotStuffPacemaker описывает ядро консенсуса
type HotStuffPacemaker struct {
	// конфигурация ядра
	config *hotcommon.Config
	// логгер ядра
	logger log.Logger
	// бэкенд
	backend *backend.HotStuffBackend

	// дескриптор подписки на событие получения сообщения
	msgevent *event.TypeMuxSubscription
	// дескриптор подписки на событие финализации блока
	finalCommittedSub *event.TypeMuxSubscription
	// дескриптор события таймаута раунда
	timeoutSub *event.TypeMuxSubscription

	// множество валидаторов ядра
	validators *hottypes.Validators

	// переменные конечного автомата
	currentView hottypes.View
	lockedQC    hottypes.QC
	highQC      hottypes.QC
	qcchain     hottypes.QCChain
	qcMu        sync.Mutex
	bls         crypto.BLS

	// контекст Pacemaker
	pacemakerCtx context.Context
	// функция отмены контекста
	pacemakerCancel context.CancelFunc
}

// NewHotStuffPacemaker создает новый объект ядра
func NewHotStuffPacemaker(bc *backend.HotStuffBackend) *HotStuffPacemaker {
	return &HotStuffPacemaker{
		config:     bc.Config,
		backend:    bc,
		validators: &bc.Vals,
		qcchain: hottypes.QCChain{
			Chain: make(map[uint64]*hottypes.QCExtra),
		},
	}
}

// getHighQC конкурентное чтение highQC
func (c *HotStuffPacemaker) getHighQC() hottypes.QC {
	c.qcMu.Lock()
	defer c.qcMu.Unlock()
	return c.highQC
}
