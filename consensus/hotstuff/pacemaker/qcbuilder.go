package pacemaker

import (
	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	blst "github.com/supranational/blst/bindings/go"
)

// QCBuilder содержит множество сообщений пришедшие валидатору раунда от узлов
type QCBuilder struct {
	Vals *types.ValidatorList
	// агрегируемая подпись
	Aggregate crypto.Signature
	// список проголосовавших валидаторов
	Voted map[uint64]struct{}
	// количество проголосовавших валидаторов
	Count  uint64
	bls    crypto.BLS
	highQC *types.QC
}

func NewQCBuilder(valSet *types.ValidatorList) *QCBuilder {
	res := &QCBuilder{
		Vals: valSet,
		Aggregate: &crypto.P2Aggregate{
			new(blst.P2Aggregate),
		},
		Voted: make(map[uint64]struct{}),
	}
	res.highQC = &types.QC{}
	res.highQC.PreviousViewNumber = -1
	return res
}

// addVerifiedMessage добавляет верифицированный голос в сборщик QC.
func (qcb *QCBuilder) Add(msg *types.Message) error {
	// проверка того что узел ещё не голосовал за этот раунд
	if _, ok := qcb.Voted[msg.ValIndex]; ok {
		return hotcommon.ErrAlreadyVoted
	}
	// увеличиваем счётчик
	qcb.Count++
	// добавляем валидатора в множество проголосовавших
	qcb.Voted[msg.ValIndex] = struct{}{}
	// добавляем подпись в агрегат
	if err := qcb.bls.Aggregate(qcb.Aggregate, msg.Signature); err != nil {
		return err
	}
	if msg.QC.CurrentViewNumber > qcb.highQC.CurrentViewNumber {
		qcb.highQC = msg.QC
	}
	return nil
}

func (qcb *QCBuilder) GetQuorum() *types.QC {
	aggregate := qcb.Aggregate.(*crypto.P2Aggregate).Aggregate
	qc := types.NewQC(uint64(len(qcb.Vals.IndexToVal)))
	qc.Signature = &crypto.P2Affine{Signature: aggregate.ToAffine()}
	for k, _ := range qcb.Voted {
		qc.ValIndexes = append(qc.ValIndexes, k)
	}
	return qc
}
