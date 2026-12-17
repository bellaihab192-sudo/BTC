package execution

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// PreparePairDurable writes and fsyncs a complete immutable BTC/EVM generation
// but deliberately does not publish HEAD. A prepared generation is noncanonical
// until PublishHEADDurable completes the compare-and-swap.
func (j *AtomicJournal) PreparePairDurable(expectedParent, forkPoint, newTip string, bitcoin, evmDescriptor []byte, evmRoot, profileFingerprint string) error {
	if !journalHash(newTip) || (expectedParent != "" && !journalHash(expectedParent)) ||
		(forkPoint != "" && !journalHash(forkPoint)) || len(bitcoin) == 0 || len(evmDescriptor) == 0 ||
		!journalHash(strings.TrimPrefix(evmRoot, "0x")) || !journalHash(profileFingerprint) {
		return errors.New("invalid or incomplete atomic BTC/EVM candidate")
	}
	var descriptor StateSnapshotDescriptor
	if err := json.Unmarshal(evmDescriptor, &descriptor); err != nil || descriptor.Version != 1 ||
		descriptor.Root.Hex() != "0x"+strings.TrimPrefix(evmRoot, "0x") {
		return errors.New("EVM descriptor root does not match atomic commit")
	}

	j.mu.Lock()
	defer j.mu.Unlock()
	current, err := j.readHeadLocked()
	if err != nil {
		return err
	}
	if current != expectedParent {
		return ErrAtomicParentMismatch
	}
	if current == newTip {
		return errors.New("new canonical tip already published")
	}
	if forkPoint != "" {
		ancestor, ancestryErr := j.isAncestorLocked(forkPoint, current)
		if ancestryErr != nil {
			return ancestryErr
		}
		if !ancestor {
			return errors.New("reorganization fork point is not an ancestor of the current canonical tip")
		}
	}

	final := filepath.Join(j.root, "generation-"+newTip)
	if _, err := os.Stat(final); err == nil {
		return errors.New("atomic generation already exists")
	} else if !os.IsNotExist(err) {
		return err
	}
	stage := filepath.Join(j.root, ".stage-"+newTip)
	if err := os.Mkdir(stage, 0700); err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	record := AtomicCommitRecord{
		Version: 1, ParentTip: expectedParent, ForkPoint: forkPoint, NewTip: newTip,
		BitcoinSHA256: journalDigest(bitcoin), EVMSHA256: journalDigest(evmDescriptor),
		EVMStateRoot: "0x" + strings.TrimPrefix(evmRoot, "0x"), ProfileFingerprint: profileFingerprint,
	}
	manifest, err := json.Marshal(record)
	if err != nil {
		return err
	}
	for _, item := range []struct {
		name  string
		data  []byte
		point string
	}{
		{"bitcoin.snapshot", bitcoin, "bitcoin_fsync"},
		{"evm.descriptor", evmDescriptor, "evm_fsync"},
		{"record.json", manifest, "record_fsync"},
	} {
		if err := journalWriteSync(filepath.Join(stage, item.name), item.data); err != nil {
			return err
		}
		if err := j.hit(item.point); err != nil {
			return err
		}
	}
	if err := journalSyncDir(stage); err != nil {
		return err
	}
	if err := j.hit("stage_dir_fsync"); err != nil {
		return err
	}
	if err := os.Rename(stage, final); err != nil {
		return err
	}
	if err := journalSyncDir(j.root); err != nil {
		return err
	}
	return j.hit("generation_rename_fsync")
}

// PublishHEADDurable is the sole canonical publication step. It verifies the
// prepared pair again, checks the expected parent and reorg ancestry, then
// atomically replaces HEAD. Stale or incomplete generations remain unreachable.
func (j *AtomicJournal) PublishHEADDurable(expectedParent, newTip string) error {
	if !journalHash(newTip) || (expectedParent != "" && !journalHash(expectedParent)) {
		return errors.New("invalid atomic HEAD publication request")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	current, err := j.readHeadLocked()
	if err != nil {
		return err
	}
	if current != expectedParent {
		return ErrAtomicParentMismatch
	}

	dir := filepath.Join(j.root, "generation-"+newTip)
	recordBytes, err := readJournalBounded(filepath.Join(dir, "record.json"), 64*1024)
	if err != nil {
		return err
	}
	var record AtomicCommitRecord
	if err := json.Unmarshal(recordBytes, &record); err != nil {
		return ErrAtomicJournalCorrupt
	}
	btc, err := readJournalBounded(filepath.Join(dir, "bitcoin.snapshot"), 1<<30)
	if err != nil {
		return err
	}
	evm, err := readJournalBounded(filepath.Join(dir, "evm.descriptor"), 1<<20)
	if err != nil {
		return err
	}
	if record.Version != 1 || record.ParentTip != expectedParent || record.NewTip != newTip ||
		!journalHash(record.BitcoinSHA256) || !journalHash(record.EVMSHA256) ||
		journalDigest(btc) != record.BitcoinSHA256 || journalDigest(evm) != record.EVMSHA256 ||
		!journalHash(strings.TrimPrefix(record.EVMStateRoot, "0x")) || !journalHash(record.ProfileFingerprint) {
		return ErrAtomicJournalCorrupt
	}
	if record.ForkPoint != "" {
		ancestor, ancestryErr := j.isAncestorLocked(record.ForkPoint, current)
		if ancestryErr != nil {
			return ancestryErr
		}
		if !ancestor {
			return errors.New("prepared reorganization fork point is no longer canonical")
		}
	}
	var descriptor StateSnapshotDescriptor
	if err := json.Unmarshal(evm, &descriptor); err != nil || descriptor.Version != 1 ||
		descriptor.Root.Hex() != record.EVMStateRoot {
		return ErrAtomicJournalCorrupt
	}

	tmp := filepath.Join(j.root, ".HEAD.tmp")
	_ = os.Remove(tmp)
	if err := journalWriteSync(tmp, []byte(newTip+"\n")); err != nil {
		return err
	}
	if err := j.hit("head_temp_fsync"); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(j.root, "HEAD")); err != nil {
		return err
	}
	if err := j.hit("head_rename"); err != nil {
		return err
	}
	return journalSyncDir(j.root)
}
