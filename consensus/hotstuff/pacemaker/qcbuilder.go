package pacemaker

import (
	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/types"
)

// QCBuilder содержит множество сообщений пришедшие валидатору раунда от узлов
type QCBuilder struct {
	Vals *types.ValidatorSet
	// агрегируемая подпись
	Sig crypto.Signature
	// список проголосовавших валидаторов
	Voted map[uint64]struct{}
	// количество проголосовавших валидаторов
	Count  uint64
	bls    crypto.BLS
	highQC types.QC
}

func NewQCBuilder() *QCBuilder {
	return &QCBuilder{}
}

// addVerifiedMessage добавляет верифицированный голос в сборщик QC.
func (qcb *QCBuilder) Add(i uint64, msg *types.Message) (err error) {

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
