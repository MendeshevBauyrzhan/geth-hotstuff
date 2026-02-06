package pacemaker

import (
	"fmt"
	"strings"
	"sync"

	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/types"
)

// newQCBuilder возвращает новый QCBuilder
func newQCBuilder(vs types.Validators) *QCBuilder {
	return &QCBuilder{
		view: &types.View{},
		Sig:  new(crypto.P2Affine),
		vals: &vs,
	}
}

// QCBuilder содержит множество сообщений пришедшие валидатору раунда от узлов
type QCBuilder struct {
	// view для которого собирается QC
	view *types.View
	vals *types.Validators
	// мьютекс необхоодим так как сбор голосов будет происходить конкурентно
	MessagesMu sync.Mutex
	// агрегируемая подпись
	Sig crypto.Signature
	// список проголосовавших валидаторов
	Voted map[uint64]struct{}
	// количество проголосовавших валидаторов
	Count  uint64
	bls    crypto.BLS
	highQC types.QC
}

// View возвращает view для которого происходит голосование.
func (qcb *QCBuilder) View() *types.View {
	return qcb.view
}

// addVerifiedMessage добавляет верифицированный голос в сборщик QC.
func (qcb *QCBuilder) Add(i uint64, msg *types.Message) (err error) {
	qcb.MessagesMu.Lock()
	defer qcb.MessagesMu.Unlock()

	// проверка того что узел ещё не голосовал за этот раунд
	if _, ok := qcb.Voted[i]; ok {
		return hotcommon.ErrAlreadyVoted
	}
	// увеличиваем счётчик
	qcb.Count++
	// добавляем валидатора в множество проголосовавших
	qcb.Voted[i] = struct{}{}
	// добавляем подпись в агрегат
	if qcb.Sig, err = qcb.bls.Aggregate(qcb.Sig, msg.Signature); err != nil {
		return err
	}
	return nil
}

// String возвращает список адресов которые уже отправили свои голоса
func (qcb *QCBuilder) String() string {
	qcb.MessagesMu.Lock()
	defer qcb.MessagesMu.Unlock()
	addresses := make([]string, 0, len(qcb.Voted))
	for v, _ := range qcb.Voted {
		addresses = append(addresses, qcb.vals.GetByIndex(v).String())
	}
	return fmt.Sprintf("[%v]", strings.Join(addresses, ", "))
}
