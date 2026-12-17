package execution

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
)

// ReadGeneration opens one exact immutable journal generation by tip hash.
// It is intended for validated reorganization replay from a known common
// ancestor. It does not change HEAD or imply that the requested generation is
// currently canonical.
func (j *AtomicJournal) ReadGeneration(tip string) (AtomicCommitRecord, []byte, []byte, error) {
	if j == nil || !journalHash(tip) {
		return AtomicCommitRecord{}, nil, nil, ErrAtomicJournalCorrupt
	}
	j.mu.Lock()
	defer j.mu.Unlock()

	dir := filepath.Join(j.root, "generation-"+tip)
	recordBytes, err := readJournalBounded(filepath.Join(dir, "record.json"), 64*1024)
	if err != nil { return AtomicCommitRecord{}, nil, nil, err }
	var record AtomicCommitRecord
	if err := json.Unmarshal(recordBytes, &record); err != nil {
		return AtomicCommitRecord{}, nil, nil, ErrAtomicJournalCorrupt
	}
	bitcoin, err := readJournalBounded(filepath.Join(dir, "bitcoin.snapshot"), 1<<30)
	if err != nil { return AtomicCommitRecord{}, nil, nil, err }
	evm, err := readJournalBounded(filepath.Join(dir, "evm.descriptor"), 1<<20)
	if err != nil { return AtomicCommitRecord{}, nil, nil, err }
	if record.Version != 1 || record.NewTip != tip ||
		!journalHash(record.BitcoinSHA256) || !journalHash(record.EVMSHA256) ||
		journalDigest(bitcoin) != record.BitcoinSHA256 ||
		journalDigest(evm) != record.EVMSHA256 ||
		!journalHash(record.ProfileFingerprint) ||
		!journalHash(strings.TrimPrefix(record.EVMStateRoot, "0x")) {
		return AtomicCommitRecord{}, nil, nil, ErrAtomicJournalCorrupt
	}
	var descriptor StateSnapshotDescriptor
	if err := json.Unmarshal(evm, &descriptor); err != nil ||
		descriptor.Version != 1 || descriptor.Root.Hex() != record.EVMStateRoot {
		return AtomicCommitRecord{}, nil, nil, ErrAtomicJournalCorrupt
	}
	return record, bitcoin, evm, nil
}

// IsAncestor reports whether ancestor belongs to the committed parent lineage
// ending at tip. Both hashes must identify complete, verifiable generations.
func (j *AtomicJournal) IsAncestor(ancestor, tip string) (bool, error) {
	if j == nil { return false, errors.New("nil atomic journal") }
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.isAncestorLocked(ancestor, tip)
}
