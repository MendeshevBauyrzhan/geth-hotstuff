package backend

import (
	"encoding/binary"
	"fmt"
	"sync"

	hotcommon "github.com/ethereum/go-ethereum/consensus/hotstuff/common"
	"github.com/ethereum/go-ethereum/consensus/hotstuff/types"
	"github.com/ethereum/go-ethereum/ethdb"
	"github.com/ethereum/go-ethereum/rlp"
)

// QCLedger содержит Key-Value БД для хранения цепочки QC
type QCStorage struct {
	// LevelDB/Pebble хранилище для последних данных
	db ethdb.Database
	// Freezer хранилище для старых данных
	freezerDb ethdb.Database
	// мьютекс для миграции
	mu sync.RWMutex

	// сколько сейчас QC в горячем хранилище
	hotCount uint64
	// максимум QC в горячем хранилище
	maxHotQC      uint64
	SetLockedQCfn func(*types.QCExtra)
	nVal          uint64
}

// Константы префиксов
const (
	qcViewPrefix    = "qc:view"
	lockedQCViewKey = "qc:locked"
	hotCountKey     = "qc:hot:count"
)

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

func (s *QCStorage) loadState() {
	s.mu.Lock()
	defer s.mu.Unlock()

	// восстанавливаем счётчик
	if data, err := s.db.Get([]byte(hotCountKey)); err == nil && len(data) == 8 {
		s.hotCount = binary.BigEndian.Uint64(data)
	}
}

func (s *QCStorage) saveState() error {
	batch := s.db.NewBatch()

	// сохраняем счётчик
	countBuf := make([]byte, 8)
	binary.BigEndian.PutUint64(countBuf, s.hotCount)
	batch.Put([]byte(hotCountKey), countBuf)

	return batch.Write()
}

func encodeUint64(n uint64) []byte {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, n)
	return buf
}

func qcViewKey(viewNumber uint64) []byte {
	return append([]byte(qcViewPrefix), encodeUint64(viewNumber)...)
}

// =======================================================================

func (s *QCStorage) SaveQC(qcExtra *types.QCExtra) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.hasQCInternal(qcExtra.QC.ViewNumber) {
		return hotcommon.ErrExistingQC
	}

	// Сохраняем QC
	data, err := rlp.EncodeToBytes(qcExtra)
	if err != nil {
		return err
	}
	if err = s.db.Put(qcViewKey(qcExtra.ViewNumber), data); err != nil {
		return err
	}
	s.hotCount++
	if s.hotCount >= s.maxHotQC {
		if err = s.freezeOneQC(); err != nil {
			return err
		} else {
			s.hotCount--
		}
	}
	return s.saveState()
}

func (s *QCStorage) UpdateQCExtra(qcExtra *types.QCExtra) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// предполагается что на viewNumber уже есть QCExtra
	// предполагается что этот QCExtra не находиться в freezer
	batch := s.db.NewBatch()
	batch.Delete(qcViewKey(qcExtra.ViewNumber))
	data, _ := rlp.EncodeToBytes(qcExtra)
	batch.Put(qcViewKey(qcExtra.ViewNumber), data)
	return batch.Write()
}

func (s *QCStorage) GetQCExtra(viewNumber uint64) (*types.QCExtra, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	qcExtra := types.NewQCExtra(viewNumber)
	key := qcViewKey(viewNumber)
	// извлечение из горячего хранилища
	if data, err := s.db.Get(key); err == nil {
		if err := rlp.DecodeBytes(data, &qcExtra); err != nil {
			return nil, err
		}
		return qcExtra, nil
	}
	if data, err := s.freezerDb.Get(key); err == nil {
		if err := rlp.DecodeBytes(data, &qcExtra); err != nil {
			return nil, err
		}
		return qcExtra, nil
	}
	return nil, fmt.Errorf("not existing types.QCExtra")
}

func (s *QCStorage) SetLockedQC(viewNumber uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.hasQCInternal(viewNumber) {
		return hotcommon.ErrEmptyDB
	}
	// предполагается что lockedQC всегда в горячем хранилище
	return s.db.Put([]byte(lockedQCViewKey), encodeUint64(viewNumber))
}

func (s *QCStorage) GetLockedQC() *types.QCExtra {
	s.mu.RLock()
	defer s.mu.RUnlock()
	// предполагается что при инициализации lockedQC создается
	// в обязательном порядке и изначально равна пустому QC
	if key, err := s.db.Get([]byte(lockedQCViewKey)); err == nil {
		if data, err := s.db.Get(key); err == nil {
			qcExtra := types.NewQCExtra(s.nVal)
			if err = rlp.DecodeBytes(data, &qcExtra); err == nil {
				return qcExtra
			}
		}
	}
	return nil
}

// qc должен существовать
// проверка не выполняется исключительно из за того что
// функция используется только в одном месте
// для получения следующего QCExtra после lockedQC
// а существование в БД lockedQC гарантируется программой
func (s *QCStorage) GetNext(qc *types.QCExtra) *types.QCExtra {
	s.mu.RLock()
	defer s.mu.RUnlock()

	it := s.db.NewIterator([]byte(qcViewPrefix), encodeUint64(qc.ViewNumber))
	defer it.Release()
	if !it.Next() {
		return nil
	}
	qcExtra := types.NewQCExtra(s.nVal)
	rlp.DecodeBytes(it.Value(), qcExtra)
	return qcExtra
}

// freezeOneQC замораживает один самый старый QC
func (s *QCStorage) freezeOneQC() error {
	it := s.db.NewIterator(nil, nil)
	defer it.Release()

	if !it.Next() {
		return hotcommon.ErrEmptyDB
	}
	key := it.Key()
	if err := s.freezerDb.Put(key, it.Value()); err != nil {
		return err
	}
	return s.db.Delete(key)
}

func (s *QCStorage) HasQC(viewNumber uint64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.hasQCInternal(viewNumber)
}

func (s *QCStorage) hasQCInternal(viewNumber uint64) bool {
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

// start, end должны существовать в БД
func (s *QCStorage) RemoveAt(start *types.QCExtra, end *types.QCExtra) {
	s.mu.Lock()
	defer s.mu.Unlock()

	it := s.db.NewIterator([]byte(qcViewPrefix), encodeUint64(start.ViewNumber))
	defer it.Release()
	batch := s.db.NewBatch()
	for !it.Next() {
		if binary.BigEndian.Uint64(it.Key()) == end.ViewNumber {
			break
		}
		batch.Delete(it.Key())
	}
	batch.Write()
}
