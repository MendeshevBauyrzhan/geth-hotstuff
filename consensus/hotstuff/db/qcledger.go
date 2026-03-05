package db

import (
	"encoding/binary"
	"sync"

	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/ethdb"
	"github.com/ethereum/go-ethereum/rlp"
)

// ключи БД
const (
	qcViewPrefix         = "qc:view"
	CommitQCExtraViewKey = "qc:commit"
	PrepareQCViewKey     = "qc:prepare"
	PrecommitQCViewKey   = "qc:precommit"
	hotCountKey          = "qc:hot:count"
)

// QCStorage хранит цепочку слотов раундов.
type QCStorage struct {
	// levelDB/pebble хранилище для последних данных
	db ethdb.Database
	// freezer хранилище для старых данных
	freezerDb ethdb.Database

	// количество слотов в горячем хранилище
	hotCount uint64
	mu       sync.Mutex
	// максимум QC в горячем хранилище
	maxHotQC    uint64
	twoFPlusOne uint64
}

// NewQCStorageWithFreezer инициализирует хранилище с freezer
func NewQCStorageWithFreezer(mainDb, freezerDb ethdb.Database, maxHotQC uint64) *QCStorage {
	s := &QCStorage{
		db:        mainDb,
		freezerDb: freezerDb,
		maxHotQC:  maxHotQC,
	}
	// восстанавливаем состояние из БД
	s.loadState()
	return s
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

// loadState восстанавливает состояние БД после перезапуска
func (s *QCStorage) loadState() {
	// восстанавливаем счётчик
	if data, err := s.db.Get([]byte(hotCountKey)); err == nil && len(data) == 8 {
		s.hotCount = binary.BigEndian.Uint64(data)
	}
}

// saveState сохраняет состояние БД
func (s *QCStorage) saveState() error {
	batch := s.db.NewBatch()

	// сохраняем счётчик
	countBuf := make([]byte, 8)
	binary.BigEndian.PutUint64(countBuf, s.hotCount)
	batch.Put([]byte(hotCountKey), countBuf)

	return batch.Write()
}

// freezeOneQC замораживает один самый старый слот
func (s *QCStorage) freezeOneQC() error {
	// итератор БД
	it := s.db.NewIterator(nil, nil)
	defer it.Release()

	// находим самый старый слот и добавляем в холодное хранилище
	if !it.Next() {
		return hotcommon.ErrEmptyDB
	}
	key := it.Key()
	if err := s.freezerDb.Put(key, it.Value()); err != nil {
		return err
	}
	// удаляем со старого хранилища
	return s.db.Delete(key)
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
	// проверяем холодное хранилище
	if has, _ := s.freezerDb.Has(qcViewKey(viewNumber)); has {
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
	// обновляем состояние
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hotCount++
	// если количество слотов в горячем хранилище превысил лимит
	if s.hotCount >= s.maxHotQC {
		// переносим один слот в холодное хранилище
		if err = s.freezeOneQC(); err != nil {
			return err
		} else {
			s.hotCount--
		}
	}
	// сохраняем состояние в БД
	return s.saveState()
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
	slot := types.NewRoundSlot(s.twoFPlusOne)
	key := qcViewKey(viewNumber)
	// извлечение из горячего хранилища
	if data, err := s.db.Get(key); err == nil {
		if err := rlp.DecodeBytes(data, &slot); err != nil {
			return nil, err
		}
		return slot, nil
	}
	// извлечение из холодного хранилища
	if data, err := s.freezerDb.Get(key); err == nil {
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
			slot := types.NewRoundSlot(s.twoFPlusOne)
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
	slot := types.NewRoundSlot(s.twoFPlusOne)
	rlp.DecodeBytes(it.Value(), slot)
	return slot
}
