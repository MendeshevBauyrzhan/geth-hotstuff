package pacemaker

import (
	hotcommon "github.com/ethereum/go-ethereum/consensus/mhotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/crypto"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
	blst "github.com/supranational/blst/bindings/go"
)

// QCBuilder структура для сборки QC.
type QCBuilder struct {
	// агрегируемая подпись
	Aggregate crypto.Signature
	// множество проголосовавших валидаторов
	Voted map[uint64]struct{}
	// количество проголосовавших валидаторов
	Count uint64
	bls   crypto.BLS
	// наивысший QC
	highQC *types.QC
}

// NewQCBuilder создает новый QCBuilder.
func NewQCBuilder(vals *types.ValidatorList) *QCBuilder {
	res := &QCBuilder{
		Aggregate: &crypto.P2Aggregate{
			Aggregate: new(blst.P2Aggregate),
		},
		Voted: make(map[uint64]struct{}),
	}
	res.highQC = &types.QC{}
	// первый QC который будет сравниваться с highQC должен оказаться больше него
	res.highQC.CurrentViewNumber = -1
	return res
}

// Add добавляет голос в QC.
func (qcb *QCBuilder) Add(msg *types.Message) error {
	// проверка того что узел ещё не голосовал за этот раунд
	if _, ok := qcb.Voted[msg.ValIndex]; ok {
		return hotcommon.ErrAlreadyVoted
	}
	// увеличиваем счётчик
	qcb.Count++
	// добавляем валидатора в множество проголосовавших
	qcb.Voted[msg.ValIndex] = struct{}{}
	// восстанавливаем подпись из сжатого представления
	sig := &crypto.P2Affine{
		Signature: new(blst.P2Affine),
	}
	sig.Uncompress(msg.Signature)
	// добавляем подпись в агрегат
	if err := qcb.bls.Aggregate(qcb.Aggregate, sig); err != nil {
		return err
	}
	// вычисляем максимальный QC
	if msg.QC.CurrentViewNumber > qcb.highQC.CurrentViewNumber {
		qcb.highQC = msg.QC
	}
	return nil
}

// GetQuorum возвращает собранный QC.
func (qcb *QCBuilder) GetQuorum() *types.QC {
	// создаем новый QC
	qc := types.NewQC(qcb.Count)
	// сжимаем агрегат
	qc.Signature = qcb.Aggregate.(*crypto.P2Aggregate).Aggregate.ToAffine().Compress()
	// добавляем список проголосовавших
	for k, _ := range qcb.Voted {
		qc.ValIndexes = append(qc.ValIndexes, k)
	}
	return qc
}
