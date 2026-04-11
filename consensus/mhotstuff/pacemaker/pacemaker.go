package pacemaker

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/consensus/mhotstuff/backend"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	hottypes "github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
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

	// номер раунда
	currentView uint64
	// номер раунда где расположен RoundSlot создающий прогресс
	lastView   uint64
	isProgress bool
	mu         sync.Mutex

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
	// таймер
	timeChan <-chan time.Time

	// отображение номеров раундов на голоса за этот раунд
	vm   map[uint64]*VoteSlot
	vmMu sync.RWMutex
	// таймауты лидера
	timeoutLiederCount atomic.Uint64
}

func (hp *HotStuffPacemaker) setReadState(lastView uint64, isProgress bool) {
	hp.mu.Lock()
	defer hp.mu.Unlock()
	hp.lastView = lastView
	hp.isProgress = isProgress
}

func (hp *HotStuffPacemaker) getReadState() (uint64, bool) {
	hp.mu.Lock()
	defer hp.mu.Unlock()
	return hp.lastView, hp.isProgress
}

func (hp *HotStuffPacemaker) setCurrentView(newValue uint64) {
	hp.currentView = newValue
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
		roundCh:         make(chan struct{}),
		vm:              make(map[uint64]*VoteSlot),
	}
}

// computeTimeout вычисляет таймаут для текущего раунда.
func (hp *HotStuffPacemaker) computeTimeout() time.Duration {
	// базовый таймаут = минимальный + прибавка на валидатора * количество валидаторов
	base := hp.MinTimeout + time.Duration(len(hp.Validators.IndexToVal))*hp.DeltaTimeout
	// экспоненциальное увеличение в зависимости от количества таймаутов произошедших подряд
	base = base * (1 << hp.timeoutCount)
	// количество таймаутов не может быть больше 30
	// так как иначе произойдет переполнение uint64
	if hp.timeoutCount > 30 {
		hp.timeoutCount = 30
	}
	// проверка на превышение максимального таймаута
	if base > hp.MaxTimeout {
		base = hp.MaxTimeout
	}
	return base
}

// sendVote отправляет голос за блок лидеру.
func (hp *HotStuffPacemaker) sendVote(viewNumber uint64, rs *hottypes.RoundSlot) error {
	// не отправляем голос самому себе
	liederIndex := hp.Validators.CalcProposer(viewNumber)
	if liederIndex == hp.Self {
		return nil
	}
	// инициализируем сообщение
	msg := &hottypes.Message{
		// тип сообщения - голос
		Dom: crypto.DomainVote,
		// голосуем за слот на PREPARE
		Content:        &hottypes.Vote{BlockHash: rs.BlockHash, PreviousViewNumber: rs.UsedViewNumber},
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
	sigBytes, _ := sig.Compress()
	msg.Signature = make([]byte, len(sigBytes))
	copy(msg.Signature, sigBytes)
	data, err := rlp.EncodeToBytes(msg)
	if err != nil {
		hp.Logger.Warn("Cannot encode vote", "vote", msg, "err", err)
	}
	// отправка лидеру
	if err = hp.SendPeer(hp.Validators.GetByIndex(liederIndex), data); err != nil {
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
	if uint64(len(signers)) != 2*hp.F()+1 {
		return false, fmt.Errorf("not enough signers %d", len(signers))
	}
	// проверяем наличие в списке указанных валидаторов
	// и формируем список публичных ключей
	publicKeys := make([]crypto.Key, 0, 2*hp.F()+1)
	for _, v := range qc.ValIndexes {
		pk := hp.Validators.GetByIndex(v)
		if pk == nil {
			return false, nil
		}
		publicKeys = append(publicKeys, crypto.Key(&pk.PublicKey))
	}
	// извлечение подписи из сжатого представления
	var sig crypto.P2Affine
	sig.Signature = new(blst.P2Affine)
	err := sig.Uncompress(qc.Signature)
	if err != nil {
		return false, err
	}
	// верификация
	verify, err := hp.bls.AggregateVerify(qc, &sig, publicKeys...)
	if err != nil {
		return false, err
	}
	return verify, nil
}
