package pacemaker

import (
	"bytes"
	"context"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/consensus/hotstuff/backend"
	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/db"
	hottypes "github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/core/state"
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

	// множество валидаторов ядра
	validators  *hottypes.ValidatorList
	reuseWindow uint64

	// переменные конечного автомата
	currentView      uint64
	commitQCExtra    *hottypes.RoundSlot
	lockedqcMu       sync.RWMutex
	prepareQCExtra   *hottypes.RoundSlot
	precommitQCExtra *hottypes.RoundSlot
	precommitMu      sync.RWMutex
	genericQCMu      sync.RWMutex
	qcStorage        *db.QCStorage

	precommitState *state.StateDB
	prepareState   *state.StateDB

	roundCh  chan struct{}
	liederCh chan struct{}
	bls      crypto.BLS

	// контекст Pacemaker
	pacemakerCtx context.Context
	// функция отмены контекста
	pacemakerCancel context.CancelFunc
	// группа ожидания
	wg sync.WaitGroup

	// переменные таймера
	// количество таймаутов произошедших подряд
	timeoutCount uint64
	minTimeout   time.Duration
	maxTimeout   time.Duration
	deltaTimeout time.Duration
	timeChan     <-chan time.Time

	vm                 map[uint64]*VoteLot
	lotMu              map[uint64]*sync.Mutex
	vmMu               sync.RWMutex
	timeoutLiederCount atomic.Uint64
}

// getLockedQC возвращает commitQCExtra конкурентно
func (c *HotStuffPacemaker) getLockedQC() *hottypes.RoundSlot {
	c.lockedqcMu.RLock()
	defer c.lockedqcMu.RUnlock()
	return c.commitQCExtra
}

func (c *HotStuffPacemaker) setLockedQC(src *hottypes.RoundSlot) {
	c.lockedqcMu.Lock()
	defer c.lockedqcMu.Unlock()
	c.commitQCExtra = src
}

func (c *HotStuffPacemaker) getPrepareQC() *hottypes.RoundSlot {
	c.genericQCMu.RLock()
	defer c.genericQCMu.RUnlock()
	return c.prepareQCExtra
}

func (c *HotStuffPacemaker) setPrepareQC(qc *hottypes.RoundSlot) {
	c.genericQCMu.Lock()
	defer c.genericQCMu.Unlock()
	c.prepareQCExtra = qc
}

func (c *HotStuffPacemaker) setPrecommitQC(qc *hottypes.RoundSlot) {
	c.precommitMu.Lock()
	defer c.precommitMu.Unlock()
	c.precommitQCExtra = qc
}

func (c *HotStuffPacemaker) getPrecommitQC() *hottypes.RoundSlot {
	c.precommitMu.RLock()
	defer c.precommitMu.RUnlock()
	return c.precommitQCExtra
}

// NewHotStuffPacemaker создает новый объект ядра
func NewHotStuffPacemaker(bc *backend.HotStuffBackend) *HotStuffPacemaker {
	res := &HotStuffPacemaker{
		config:       bc.Config,
		backend:      bc,
		validators:   &bc.Vals,
		minTimeout:   time.Duration(bc.Config.MinTimeout) * time.Millisecond,
		deltaTimeout: time.Duration(bc.Config.DeltaTimeout) * time.Millisecond,
		maxTimeout:   time.Duration(bc.Config.DeltaTimeout) * time.Millisecond,
		roundCh:      make(chan struct{}),
		qcStorage:    bc.QCStorage,
		vm:           make(map[uint64]*VoteLot),
		lotMu:        make(map[uint64]*sync.Mutex),
	}
	return res
}

func (c *HotStuffPacemaker) computeTimeout() time.Duration {
	base := c.minTimeout + time.Duration(len(c.validators.IndexToVal))*c.deltaTimeout
	base = base * (1 << c.timeoutCount)
	// экспоненциальный бэкоф
	// защита от переполнения shift
	if c.timeoutCount > 30 {
		c.timeoutCount = 30
	}
	if base > c.maxTimeout {
		base = c.maxTimeout
	}
	return base
}

// sendVote реализует одноименную функцию отправку голоса из спецификации
func (c *HotStuffPacemaker) sendVote(viewNumber uint64) error {
	msg := &hottypes.Message{
		Dom:            crypto.DomainVote,
		Content:        hottypes.Vote{BlockHash: c.getPrepareQC().BlockHash, PreviousViewNumber: c.getPrepareQC().UsedViewNumber},
		UsedViewNumber: viewNumber,
		QC:             c.getPrepareQC().QC,
		ValIndex:       c.backend.Self,
	}
	var err error
	msg.Signature, err = c.bls.Sign(msg, c.backend.SecretKey)
	if err != nil {
		return err
	}
	buf := new(bytes.Buffer)
	if err = msg.EncodeRLP(buf); err != nil {
		return err
	}
	if err = c.backend.SendPeer(c.validators.GetByIndex(c.validators.CalcProposer(msg.UsedViewNumber)), buf.Bytes()); err != nil {
		return err
	}
	return nil
}

func (c *HotStuffPacemaker) VerifyQC(qc *hottypes.QC) (bool, error) {
	if qc.CurrentViewNumber <= qc.PreviousViewNumber {
		return false, nil
	}
	// проверка 2f+1 подписей, проверка уникальности подписей,
	// проверка вхождения в список валидаторов
	signers := make(map[uint64]struct{})
	// отсекаем повторяющиеся элементы
	for _, v := range qc.ValIndexes {
		signers[v] = struct{}{}
	}
	quorum := int(math.Ceil(2 * float64(len(c.validators.IndexToVal)) / 3))
	if len(signers) != quorum {
		return false, nil
	}
	// проверяем наличие в списке валидаторов
	publicKeys := make([]crypto.Key, 0, quorum)
	for _, v := range qc.ValIndexes {
		pk := c.validators.GetByIndex(v)
		if pk == nil {
			return false, nil
		}
		publicKeys = append(publicKeys, crypto.Key(&pk.PublicKey))
	}
	// проверяем агрегат
	// получение списка публичных ключей

	verify, err := c.bls.AggregateVerify(qc, qc.Signature, publicKeys...)
	if err != nil {
		return false, err
	}
	return verify, nil
}
