package core

import (
	"container/heap"
	"context"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/backend"
	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	hottypes "github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/validator"
	ibfttypes "github.com/ethereum/go-ethereum/consensus/istanbul/ibft/types"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/event"
	"github.com/ethereum/go-ethereum/log"
	"gopkg.in/karalabe/cookiejar.v2/collections/prque"
)

// New создает новое ядро консенсуса
func New(backend backend.Backend, config *hotcommon.Config) *HotStuffPacemaker {
	c := &HotStuffPacemaker{
		config:             config,
		address:            backend.Address(),
		state:              ibfttypes.StateAcceptRequest,
		handlerWg:          new(sync.WaitGroup),
		logger:             log.New("address", backend.Address()),
		backend:            backend,
		backlogsMu:         new(sync.Mutex),
		pendingRequests:    prque.New(),
		pendingRequestsMu:  new(sync.Mutex),
		consensusTimestamp: time.Time{},
	}

	c.backlogs, _ = NewBacklog(128)

	c.validateFn = c.checkValidatorSignature
	c.backlog = make(Prque, 0)
	heap.Init(&c.backlog)
	return c
}

// ----------------------------------------------------------------------------

// HotStuffPacemaker описывает ядро консенсуса
type HotStuffPacemaker struct {
	// конфигурация ядра
	config *hotcommon.Config
	// логгер ядра
	logger log.Logger
	// бэкенд
	backend backend.HotStuffBackend

	// дескриптор подписки на событие изменения блок-чейна (получение нового блока)
	msgevent *event.TypeMuxSubscription
	// дескриптор подписки на событие финализации блока
	finalCommittedSub *event.TypeMuxSubscription
	// десриптор события таймаута раунда
	timeoutSub *event.TypeMuxSubscription

	// множество валидаторов ядра
	valSet hottypes.Validators

	// отложенные сообщения
	backlog Prque

	// текущий раунд консенсуса
	current *roundState

	// lockedQC, genericQC из спецификации протокола
	lockedQC  hottypes.QC
	genericQC hottypes.QC
	// цепочка сертификатов кворума
	qcchain hottypes.QCChain
	highQC  hottypes.QC
	bls     crypto.BLS

	// для синхронизации горутин
	handlerWg *sync.WaitGroup
	// контекст ядра
	pacemakerCtx context.Context
	// функция отмены контекста
	pacemakerCancel context.CancelFunc
}

// broadcast распространяет сообщение
func (c *HotStuffPacemaker) broadcast(msg *types.Message) {
	logger := c.logger.New("state", c.state)

	payload, err := c.finalizeMessage(msg)
	if err != nil {
		logger.Error("Failed to finalize message", "msg", msg, "err", err)
		return
	}

	// Broadcast payload
	if err = c.backend.Broadcast(c.valSet, msg.Code, payload); err != nil {
		logger.Error("Failed to broadcast message", "msg", msg, "err", err)
		return
	}
}

// IsProposer проверяет является ли узел валидатором
func (c *HotStuffPacemaker) IsProposer() bool {
	v := c.valSet
	if v == nil {
		return false
	}
	return v.IsProposer(c.backend.Address())
}

func (c *HotStuffPacemaker) IsCurrentProposal(blockHash common.Hash) bool {
	return c.current != nil && c.current.pendingRequest != nil && c.current.pendingRequest.Proposal.Hash() == blockHash
}
