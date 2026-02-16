package pacemaker

import (
	"bytes"
	"context"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/common"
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

	// множество валидаторов ядра
	validators *hottypes.ValidatorSet

	// переменные конечного автомата
	currentView atomic.Uint64
	isLeader    atomic.Bool
	lockedQC    *hottypes.QCExtra
	lockedqcMu  sync.Mutex
	genericQC   *hottypes.QCExtra
	genericQCMu sync.Mutex
	qcStorage   *backend.QCStorage
	qcbuilder   *QCBuilder

	roundCh chan struct{}
	bls     crypto.BLS

	// контекст Pacemaker
	pacemakerCtx context.Context
	// функция отмены контекста
	pacemakerCancel context.CancelFunc
	// группа ожидания
	wg sync.WaitGroup

	// переменные таймера
	// количество таймаутов произошедших подряд
	timeoutCount    uint64
	minTimeout      time.Duration
	maxTimeoutCount uint64
	deltaTimeout    time.Duration
	timeChan        <-chan time.Time
}

// getLockedQC возвращает lockedQC конкурентно
func (c *HotStuffPacemaker) getLockedQC() *hottypes.QCExtra {
	c.lockedqcMu.Lock()
	defer c.lockedqcMu.Unlock()
	return c.lockedQC
}

func (c *HotStuffPacemaker) setLockedQC(src *hottypes.QCExtra) {
	c.lockedqcMu.Lock()
	defer c.lockedqcMu.Unlock()
	c.lockedQC = src
}

func (c *HotStuffPacemaker) getGenericQC() *hottypes.QCExtra {
	c.genericQCMu.Lock()
	defer c.genericQCMu.Unlock()
	return c.genericQC
}

func (c *HotStuffPacemaker) setGenericQC(qc *hottypes.QCExtra) {
	c.genericQCMu.Lock()
	defer c.genericQCMu.Unlock()
	c.genericQC = qc
}

// NewHotStuffPacemaker создает новый объект ядра
func NewHotStuffPacemaker(bc *backend.HotStuffBackend) *HotStuffPacemaker {
	return &HotStuffPacemaker{
		config:          bc.Config,
		backend:         bc,
		validators:      &bc.Vals,
		minTimeout:      time.Duration(bc.Config.MinTimeout) * time.Millisecond,
		deltaTimeout:    time.Duration(bc.Config.DeltaTimeout) * time.Millisecond,
		maxTimeoutCount: bc.Config.MaxTimeoutCount,
		roundCh:         make(chan struct{}),
		qcStorage:       bc.QCStorage,
		qcbuilder:       NewQCBuilder(),
	}
}

func (c *HotStuffPacemaker) computeTimeout() time.Duration {
	base := c.minTimeout + time.Duration(len(c.validators.IndexToVal))*c.deltaTimeout
	// экспоненциальный бэкоф
	if c.timeoutCount > c.maxTimeoutCount {
		c.timeoutCount = c.maxTimeoutCount
	}
	return base * (1 << c.timeoutCount)
}

// sendVote реализует одноименную функцию отправку голоса из спецификации
func (c *HotStuffPacemaker) sendVote(viewNumber uint64, justify *hottypes.QC, hash common.Hash) error {
	msg := &hottypes.Message{
		Dom:        crypto.DomainVote,
		Msg:        hottypes.Vote{BlockHash: hash},
		ViewNumber: viewNumber,
		Justify:    justify,
		ValIndex:   c.backend.Self,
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
	if err = c.backend.SendPeer(c.validators.GetByIndex(c.validators.CalcProposer(msg.ViewNumber)), buf.Bytes()); err != nil {
		return err
	}
	return nil
}

func (c *HotStuffPacemaker) VerifyQC(qc *hottypes.QC) (bool, error) {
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

	verify, err := c.bls.AggregateVerify(qc, qc.Sig, publicKeys...)
	if err != nil {
		return false, err
	}
	return verify, nil
}
