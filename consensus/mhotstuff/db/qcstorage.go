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

// database keys
const (
	rsViewPrefix     = "rs:view"
	CommitViewKey    = "rs:commit"
	PrepareViewKey   = "rs:prepare"
	PrecommitViewKey = "rs:precommit"
)

// QCStorage stores the chain of round slots.
type QCStorage struct {
	// storage for recent data
	db          ethdb.Database
	TwoFPlusOne uint64
}

// NewQCStorage initializes the storage with a freezer
func NewQCStorage(datadir string, genesisHash common.Hash, twoFPlusOne uint64) (*QCStorage, error) {
	logger := log.New("module", "qcstorage")
	logger.Info("Initializing QCStorage", "datadir", datadir)

	// path to LevelDB
	dir := filepath.Join(datadir, "geth", "qcdata")
	ancientPath := filepath.Join(dir, "ancient")

	// open LevelDB
	db, err := rawdb.NewLevelDBDatabaseWithFreezer(dir, 128, 2048, ancientPath, "rs", false)
	if err != nil {
		return nil, err
	}
	qcStorage := &QCStorage{
		db: db,
	}
	// if the DB has just been created
	if first, _ := qcStorage.GetSlot(0); first == nil {
		// RoundSlot for the genesis block
		rs := &types.RoundSlot{
			QC:             types.NewQC(twoFPlusOne),
			BlockHash:      genesisHash,
			Proposal:       nil,
			Height:         0,
			UsedViewNumber: 0,
			Signature:      make([]byte, 1),
		}
		if err = qcStorage.SaveSlot(rs); err != nil {
			return nil, err
		}
		// set initial positions for phases
		if err = qcStorage.SetPhase(CommitViewKey, 0); err != nil {
			return nil, err
		}
		if err = qcStorage.SetPhase(PrepareViewKey, 0); err != nil {
			return nil, err
		}
		if err = qcStorage.SetPhase(PrecommitViewKey, 0); err != nil {
			return nil, err
		}
	}
	log.Info("Initialized QCStorage")
	return qcStorage, nil
}

// Close closes the DB
func (s *QCStorage) Close() error {
	return s.db.Close()
}

// encodeUint64 encodes uint64 to []byte (BigEndian)
func encodeUint64(n uint64) []byte {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, n)
	return buf
}

// rsViewKey returns the record key for the specified round number
func rsViewKey(viewNumber uint64) []byte {
	return append([]byte(rsViewPrefix), encodeUint64(viewNumber)...)
}

// PhaseShift performs the phase shift for PREPARE, PRE-COMMIT, COMMIT
func (s *QCStorage) PhaseShift(view uint64) error {
	// slot currently in PRE-COMMIT
	oldPreCommitView, _ := s.db.Get([]byte(PrecommitViewKey))
	// slot currently in PREPARE
	oldPrepareQCView, _ := s.db.Get([]byte(PrepareViewKey))
	batch := s.db.NewBatch()
	// new slot moves to PREPARE
	if err := batch.Put([]byte(PrepareViewKey), encodeUint64(view)); err != nil {
		return err
	}
	// slot that was in PREPARE moves to PRE-COMMIT
	if err := batch.Put([]byte(PrecommitViewKey), oldPrepareQCView); err != nil {
		return err
	}
	// slot that was in PRE-COMMIT moves to COMMIT
	if err := batch.Put([]byte(CommitViewKey), oldPreCommitView); err != nil {
		return err
	}
	// write to DB
	err := batch.Write()
	if err != nil {
		return err
	}
	return nil
}

// HasSlot checks for the existence of a slot for the given round.
func (s *QCStorage) HasSlot(viewNumber uint64) bool {
	// check hot storage
	if has, _ := s.db.Has(rsViewKey(viewNumber)); has {
		return true
	}
	return false
}

// SaveSlot saves a slot to the DB
func (s *QCStorage) SaveSlot(rs *types.RoundSlot) error {
	// check for slot existence
	if s.HasSlot(rs.UsedViewNumber) {
		return hotcommon.ErrExistingSlot
	}

	// save the slot
	data, err := rlp.EncodeToBytes(rs)
	if err != nil {
		return err
	}
	if err = s.db.Put(rsViewKey(rs.UsedViewNumber), data); err != nil {
		return err
	}
	return nil
}

// UpdateSlot updates a slot
// (it is assumed that the slot with the specified round number is in hot storage).
func (s *QCStorage) UpdateSlot(rs *types.RoundSlot) error {
	batch := s.db.NewBatch()
	if err := batch.Delete(rsViewKey(rs.UsedViewNumber)); err != nil {
		return err
	}
	data, _ := rlp.EncodeToBytes(rs)
	if err := batch.Put(rsViewKey(rs.UsedViewNumber), data); err != nil {
		return err
	}
	return batch.Write()
}

// Remove removes a slot from the DB.
func (s *QCStorage) Remove(view uint64) error {
	return s.db.Delete(rsViewKey(view))
}

// RemoveBetween removes elements in the interval (start, end)
func (s *QCStorage) RemoveBetween(start, end uint64) error {
	batch := s.db.NewBatch()
	for i := start + 1; i < end; i++ {
		if err := batch.Delete(rsViewKey(i)); err != nil {
			return err
		}
	}
	return batch.Write()
}

// GetSlot returns the slot for the given round number.
func (s *QCStorage) GetSlot(viewNumber uint64) (*types.RoundSlot, error) {
	slot := types.NewRoundSlot(s.TwoFPlusOne)
	key := rsViewKey(viewNumber)
	// retrieve from hot storage
	if data, err := s.db.Get(key); err == nil {
		if err := rlp.DecodeBytes(data, &slot); err != nil {
			return nil, err
		}
		return slot, nil
	}
	return nil, hotcommon.ErrNotExistingSlot
}

// SetPhase performs a phase shift for a single slot.
func (s *QCStorage) SetPhase(key string, viewNumber uint64) error {
	// check for slot existence
	if !s.HasSlot(viewNumber) {
		return hotcommon.ErrNotExistingSlot
	}
	// phase shift
	return s.db.Put([]byte(key), encodeUint64(viewNumber))
}

// GetPhaseSlot returns the slot that is in the specified phase.
func (s *QCStorage) GetPhaseSlot(key string) *types.RoundSlot {
	// get viewNumber where the slot is in the specified phase
	if view, err := s.db.Get([]byte(key)); err == nil {
		// read slot from DB
		if slot, err := s.GetSlot(binary.BigEndian.Uint64(view)); err == nil {
			return slot
		}
	}
	return nil
}

// GetNextSlot returns the next slot after the slot at the given round number.
func (s *QCStorage) GetNextSlot(view uint64) *types.RoundSlot {
	// DB iterator
	it := s.db.NewIterator([]byte(rsViewPrefix), encodeUint64(view))
	defer it.Release()
	// get the next element
	if !it.Next() {
		return nil
	}
	if !it.Next() {
		return nil
	}
	slot := types.NewRoundSlot(s.TwoFPlusOne)
	rlp.DecodeBytes(it.Value(), slot)
	return slot
}
