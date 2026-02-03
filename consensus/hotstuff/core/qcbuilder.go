package core

import (
	"fmt"
	"strings"
	"sync"

	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/types"
)

// newQCBuilder возвращает новый QCBuilder
func newQCBuilder(valSet types.Validators) *QCBuilder {
	return &QCBuilder{
		view:   &types.View{},
		Sig:    new(crypto.P2Affine),
		ValSet: valSet,
	}
}

// QCBuilder содержит множество сообщений пришедшие валидатору раунда от узлов
type QCBuilder struct {
	// view для которого собирается QC
	view *types.View
	// множество валидаторов с которых мы ждём голоса
	ValSet types.Validators
	// мьютекс необхоодим так как сбор голосов будет происходить конкурентно
	MessagesMu sync.Mutex
	// агрегируемая подпись
	Sig crypto.Signature
	// список проголосовавших валидаторов
	Voted map[uint64]struct{}
	// количество проголосовавших валидаторов
	Count uint64
	bls   crypto.BLS
}

// View возвращает view для которого происходит голосование.
func (ms *QCBuilder) View() *types.View {
	return ms.view
}

// Add выполняет верификацию голоса и добавляет его в сборщик QC.
func (ms *QCBuilder) Add(msg *types.Message) error {
	ms.MessagesMu.Lock()
	defer ms.MessagesMu.Unlock()

	if err := ms.verify(msg); err != nil {
		return err
	}

	return ms.addVerifiedMessage(msg)
}

// verify выполняет верификацию голоса валидатора
func (qcb *QCBuilder) verify(msg *types.Message) error {
	// Проверка того что узел отправивший сообщение находиться в списке валидаторов
	if i, ok := qcb.ValSet.In(msg.Validator); !ok {
		return hotcommon.ErrUnauthorizedAddress
		// проверка того что узел ещё не голосовал за этот раунд
	} else if _, ok := qcb.Voted[i]; ok {
		return hotcommon.ErrAlreadyVoted
	}

	// проверяем соответствие раунда сообщения раунду сборщика QC
	if qcb.view.Cmp(msg.View) != 0 {
		return hotcommon.ErrInvalidMessage
	}
	// проверяем саму подпись
	verify, err := qcb.bls.Verify(msg, msg.Signature, &msg.Validator.PublicKey)
	if err != nil {
		return err
	}
	if !verify {
		return hotcommon.ErrInvalidSigner
	}
	// проверяем агрегат
	// извлечение публичных ключей
	qcb.bls.AggregateVerify(msg.Justify, msg.Justify.Sig)
	return nil
}

// addVerifiedMessage добавляет верифицированный голос в сборщик QC.
func (qcb *QCBuilder) addVerifiedMessage(msg *types.Message) (err error) {
	// увеличиваем счётчик
	qcb.Count++
	// получение индекса валидатора по адресу
	i, _ := qcb.ValSet.In(msg.Validator)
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
		addresses = append(addresses, qcb.ValSet.GetByIndex(v).String())
	}
	return fmt.Sprintf("[%v]", strings.Join(addresses, ", "))
}
