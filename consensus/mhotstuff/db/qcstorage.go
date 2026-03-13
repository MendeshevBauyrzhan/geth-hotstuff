package db

import (
	"encoding/binary"
	"path/filepath"

	"github.com/ethereum/go-ethereum/common"
	hotcommon "github.com/ethereum/go-ethereum/consensus/mhotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/mhotstuff/types"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/ethdb"
	"github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/rlp"
)

// ключи БД
const (
	qcViewPrefix         = "rs:view"
	CommitQCExtraViewKey = "rs:commit"
	PrepareQCViewKey     = "rs:prepare"
	PrecommitQCViewKey   = "rs:precommit"
)

// QCStorage хранит цепочку слотов раундов.
type QCStorage struct {
	// хранилище для последних данных
	db          ethdb.Database
	TwoFPlusOne uint64
}

// NewQCStorage инициализирует хранилище с freezer
func NewQCStorage(datadir string, genesisHash common.Hash) *QCStorage {
	logger := log.New("module", "qcstorage")
	logger.Info("Initializing QCStorage", "datadir", datadir)

	// путь к LevelDB
	dir := filepath.Join(datadir, "geth", "qcdata")
	// открываем LevelDB
	db, err := rawdb.NewLevelDBDatabaseWithFreezer(dir, 128, 2048, "ancient", "rs", false)
	if err != nil {
		log.Crit("Failed to initialize QCStorage", "err", err)
		return nil
	}
	qcStorage := &QCStorage{
		db: db,
	}
	// если БД только создана
	if first, _ := qcStorage.GetSlot(0); first == nil {
		// RoundSlot для генезис блока
		rs := &types.RoundSlot{
			QC:             nil,
			BlockHash:      genesisHash,
			Proposal:       nil,
			Height:         0,
			UsedViewNumber: 0,
			Signature:      nil,
		}
		qcStorage.SaveSlot(rs)
		// устанавливаем начальные позиции для фаз
		qcStorage.SetPhase(CommitQCExtraViewKey, 0)
		qcStorage.SetPhase(PrepareQCViewKey, 0)
		qcStorage.SetPhase(PrecommitQCViewKey, 0)
	}

	log.Info("Initialized QCStorage")
	return qcStorage
}

// Close закрывает БД
func (s *QCStorage) Close() error {
	return s.db.Close()
}

// encodeUint64 кодирует uint64 в []byte (BigEndian)
func encodeUint64(n uint64) []byte {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, n)
	return buf
}

// qcViewKey возвращает ключ записи с указанным номером раунда
func qcViewKey(viewNumber uint64) []byte {
	return append([]byte(qcViewPrefix), encodeUint64(viewNumber)...)
}

// PhaseShift осуществляет смену фаз PREPARE, PRE-COMMIT, COMMIT
func (s *QCStorage) PhaseShift(view uint64) error {
	// слот находящийся на PRE-COMMIT
	oldPreCommitView, _ := s.db.Get([]byte(PrecommitQCViewKey))
	// слот находящийся на PREPARE
	oldPrepareQCView, _ := s.db.Get([]byte(PrepareQCViewKey))
	batch := s.db.NewBatch()
	// новый слот переходит в PREPARE
	if err := batch.Put([]byte(PrepareQCViewKey), encodeUint64(view)); err != nil {
		return err
	}
	// слот находившийся в PREPARE переходит на PRE-COMMIT
	if err := batch.Put([]byte(PrecommitQCViewKey), oldPrepareQCView); err != nil {
		return err
	}
	// слот находившийся в PRE-COMMIT переходит на COMMIT
	if err := batch.Put([]byte(CommitQCExtraViewKey), oldPreCommitView); err != nil {
		return err
	}
	// запись в БД
	err := batch.Write()
	if err != nil {
		return err
	}
	return nil
}

// HasSlot проверяет наличие слота по заданному раунду.
func (s *QCStorage) HasSlot(viewNumber uint64) bool {
	// проверяем горячее хранилище
	if has, _ := s.db.Has(qcViewKey(viewNumber)); has {
		return true
	}
	return false
}

// SaveSlot сохраняет слот в БД
func (s *QCStorage) SaveSlot(rs *types.RoundSlot) error {
	// проверка наличия слота
	if s.HasSlot(rs.UsedViewNumber) {
		return hotcommon.ErrExistingSlot
	}

	// сохраняем слот
	data, err := rlp.EncodeToBytes(rs)
	if err != nil {
		return err
	}
	if err = s.db.Put(qcViewKey(rs.UsedViewNumber), data); err != nil {
		return err
	}
	return nil
}

// UpdateSlot обновляет слот
// (предполагается что слот с указанным номером раунда находиться в горячем хранилище).
func (s *QCStorage) UpdateSlot(rs *types.RoundSlot) error {
	batch := s.db.NewBatch()
	if err := batch.Delete(qcViewKey(rs.UsedViewNumber)); err != nil {
		return err
	}
	data, _ := rlp.EncodeToBytes(rs)
	if err := batch.Put(qcViewKey(rs.UsedViewNumber), data); err != nil {
		return err
	}
	return batch.Write()
}

// Remove удаляет слот из БД.
func (s *QCStorage) Remove(view uint64) error {
	return s.db.Delete(qcViewKey(view))
}

// GetSlot возвращает слот по номеру раунда.
func (s *QCStorage) GetSlot(viewNumber uint64) (*types.RoundSlot, error) {
	slot := types.NewRoundSlot(s.TwoFPlusOne)
	key := qcViewKey(viewNumber)
	// извлечение из горячего хранилища
	if data, err := s.db.Get(key); err == nil {
		if err := rlp.DecodeBytes(data, &slot); err != nil {
			return nil, err
		}
		return slot, nil
	}
	return nil, hotcommon.ErrNotExistingSlot
}

// SetPhase выполняет смену фазы для одного слота.
func (s *QCStorage) SetPhase(key string, viewNumber uint64) error {
	// проверка существования слота
	if !s.HasSlot(viewNumber) {
		return hotcommon.ErrNotExistingSlot
	}
	// смена фазы
	return s.db.Put([]byte(key), encodeUint64(viewNumber))
}

// GetPhaseSlot возвращает слот который находиться в заданной фазе.
func (s *QCStorage) GetPhaseSlot(key string) *types.RoundSlot {
	// получение viewNumber где находиться слот в указанной фазе
	if view, err := s.db.Get([]byte(key)); err == nil {
		// чтение слота из БД
		if data, err := s.db.Get(view); err == nil {
			slot := types.NewRoundSlot(s.TwoFPlusOne)
			if err = rlp.DecodeBytes(data, &slot); err == nil {
				return slot
			}
		}
	}
	return nil
}

// GetNextSlot возвращает следующий слот после слота который находиться по заданному номеру раунда.
func (s *QCStorage) GetNextSlot(view uint64) *types.RoundSlot {
	// итератор БД
	it := s.db.NewIterator([]byte(qcViewPrefix), encodeUint64(view))
	defer it.Release()
	// получение следующего элемента
	if !it.Next() {
		return nil
	}
	slot := types.NewRoundSlot(s.TwoFPlusOne)
	rlp.DecodeBytes(it.Value(), slot)
	return slot
}
