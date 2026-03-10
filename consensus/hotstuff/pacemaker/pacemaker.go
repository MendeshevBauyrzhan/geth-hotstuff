package pacemaker

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/consensus/hotstuff/backend"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	hottypes "github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/event"
	"github.com/ethereum/go-ethereum/rlp"
	blst "github.com/supranational/blst/bindings/go"
)

// HotStuffPacemaker реализует Pacemaker.
type HotStuffPacemaker struct {
	// бэкенд
	*backend.HotStuffBackend
	// дескриптор подписки на событие консенсусных сообщений
	msgevent *event.TypeMuxSubscription

	// окно переиспользования
	reuseWindow uint64
	// номер раунда
	currentView uint64

	// PREPARE, PRE-COMMIT, COMMIT слоты
	commitSlot    *hottypes.RoundSlot
	prepareSlot   *hottypes.RoundSlot
	precommitSlot *hottypes.RoundSlot
	commitMu      sync.RWMutex
	precommitMu   sync.RWMutex
	prepareMU     sync.RWMutex

	// копии состояния для быстрой проверки двойных трат
	// и валидности транзакций
	precommitState *state.StateDB
	prepareState   *state.StateDB

	// каналы передачи таймаута валидатора и лидера
	roundCh chan struct{}
	// методы схемы подписания и агрегации BLS
	bls crypto.BLS

	// контекст Pacemaker
	pacemakerCtx context.Context
	// функция отмены контекста
	pacemakerCancel context.CancelFunc
	// группа ожидания
	wg sync.WaitGroup

	// количество таймаутов произошедших подряд
	timeoutCount uint64
	// минимальный таймаут
	minTimeout time.Duration
	// максимальный таймаут
	maxTimeout time.Duration
	// прибавка на валидатора
	deltaTimeout time.Duration
	// таймер
	timeChan <-chan time.Time

	// отображение номеров раундов на голоса за этот раунд
	vm   map[uint64]*VoteSlot
	vmMu sync.RWMutex
	// таймауты лидера
	timeoutLiederCount atomic.Uint64
}

func (hp *HotStuffPacemaker) getCommitSlot() *hottypes.RoundSlot {
	hp.commitMu.RLock()
	defer hp.commitMu.RUnlock()
	return hp.commitSlot
}

func (hp *HotStuffPacemaker) setCommitSlot(rs *hottypes.RoundSlot) {
	hp.commitMu.Lock()
	defer hp.commitMu.Unlock()
	hp.commitSlot = rs
}

func (hp *HotStuffPacemaker) getPrepareSlot() *hottypes.RoundSlot {
	hp.prepareMU.RLock()
	defer hp.prepareMU.RUnlock()
	return hp.prepareSlot
}

func (hp *HotStuffPacemaker) setPrepareSlot(rs *hottypes.RoundSlot) {
	hp.prepareMU.Lock()
	defer hp.prepareMU.Unlock()
	hp.prepareSlot = rs
}

func (hp *HotStuffPacemaker) getPrecommitSlot() *hottypes.RoundSlot {
	hp.precommitMu.RLock()
	defer hp.precommitMu.RUnlock()
	return hp.precommitSlot
}

func (hp *HotStuffPacemaker) setPrecommitSlot(rs *hottypes.RoundSlot) {
	hp.precommitMu.Lock()
	defer hp.precommitMu.Unlock()
	hp.precommitSlot = rs
}

// NewHotStuffPacemaker создает новый HotStuffPacemaker.
func NewHotStuffPacemaker(bc *backend.HotStuffBackend) *HotStuffPacemaker {
	return &HotStuffPacemaker{
		HotStuffBackend: bc,
		minTimeout:      time.Duration(bc.Config.MinTimeout) * time.Millisecond,
		deltaTimeout:    time.Duration(bc.Config.DeltaTimeout) * time.Millisecond,
		maxTimeout:      time.Duration(bc.Config.DeltaTimeout) * time.Millisecond,
		roundCh:         make(chan struct{}),
		vm:              make(map[uint64]*VoteSlot),
	}
}

// computeTimeout вычисляет таймаут для текущего раунда.
func (hp *HotStuffPacemaker) computeTimeout() time.Duration {
	// базовый таймаут = минимальный + прибавка на валидатора * количество валидаторов
	base := hp.minTimeout + time.Duration(len(hp.Validators.IndexToVal))*hp.deltaTimeout
	// экспоненциальное увеличение в зависимости от количества таймаутов произошедших подряд
	base = base * (1 << hp.timeoutCount)
	// количество таймаутов не может быть больше 30
	// так как иначе произойдет переполнение uint64
	if hp.timeoutCount > 30 {
		hp.timeoutCount = 30
	}
	// проверка на превышение максимального таймаута
	if base > hp.maxTimeout {
		base = hp.maxTimeout
	}
	return base
}

// sendVote отправляет голос за блок лидеру.
func (hp *HotStuffPacemaker) sendVote(viewNumber uint64, rs *hottypes.RoundSlot) error {
	// инициализируем сообщение
	msg := &hottypes.Message{
		// тип сообщения - голос
		Dom: crypto.DomainVote,
		// голосуем за слот на PREPARE
		Content:        hottypes.Vote{BlockHash: rs.BlockHash, PreviousViewNumber: rs.UsedViewNumber},
		UsedViewNumber: viewNumber,
		QC:             rs.QC,
		ValIndex:       hp.Self,
	}
	// подписываем сообщение
	sig, err := hp.bls.Sign(msg, hp.SecretKey)
	if err != nil {
		hp.Logger.Warn("Cannot sign vote", "vote", msg, "err", err)
		return err
	}
	// сохраняем сжатое представление подписи
	msg.Signature, _ = sig.Compress()
	data, err := rlp.EncodeToBytes(msg)
	// отправка лидеру
	if err = hp.SendPeer(hp.Validators.GetByIndex(hp.Validators.CalcProposer(msg.UsedViewNumber)), data); err != nil {
		return err
	}
	return nil
}

// VerifyQC валидирует QC.
func (hp *HotStuffPacemaker) VerifyQC(qc *hottypes.QC) (bool, error) {
	// отсекаем повторяющихся валидаторов
	signers := make(map[uint64]struct{})
	for _, v := range qc.ValIndexes {
		signers[v] = struct{}{}
	}
	// выходим если количество подписей не равно кворуму
	if uint64(len(signers)) != hp.F() {
		return false, nil
	}
	// проверяем наличие в списке указанных валидаторов
	// и формируем список публичных ключей
	publicKeys := make([]crypto.Key, 0, hp.F())
	for _, v := range qc.ValIndexes {
		pk := hp.Validators.GetByIndex(v)
		if pk == nil {
			return false, nil
		}
		publicKeys = append(publicKeys, crypto.Key(&pk.PublicKey))
	}
	// извлечение подписи из сжатого представления
	var sig crypto.P2Aggregate
	sig.Aggregate = new(blst.P2Aggregate)
	sig.Uncompress(qc.Signature)
	// верификация
	verify, err := hp.bls.AggregateVerify(qc, &sig, publicKeys...)
	if err != nil {
		return false, err
	}
	return verify, nil
}
