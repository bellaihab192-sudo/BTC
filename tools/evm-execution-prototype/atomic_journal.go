package execution

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// AtomicJournal is the single publication point for paired BTC/EVM state.
// Payloads are immutable generations; HEAD alone selects canonicality.
type AtomicJournal struct {
	root string
	mu sync.Mutex
	// failpoint is test-only fault injection. Production callers leave it nil.
	failpoint func(string) error
}

type AtomicCommitRecord struct {
	Version int `json:"version"`
	ParentTip string `json:"parent_tip"`
	ForkPoint string `json:"fork_point,omitempty"`
	NewTip string `json:"new_tip"`
	BitcoinSHA256 string `json:"bitcoin_sha256"`
	EVMSHA256 string `json:"evm_sha256"`
	EVMStateRoot string `json:"evm_state_root"`
	ProfileFingerprint string `json:"profile_fingerprint"`
}

var (
	ErrAtomicJournalCorrupt = errors.New("atomic BTC/EVM journal is corrupt")
	ErrAtomicParentMismatch = errors.New("atomic BTC/EVM journal parent mismatch")
)

func NewAtomicJournal(root string) (*AtomicJournal, error) {
	if strings.TrimSpace(root) == "" { return nil, errors.New("empty atomic journal path") }
	if err := os.MkdirAll(root, 0700); err != nil { return nil, err }
	return &AtomicJournal{root: root}, nil
}

func journalDigest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func journalHash(s string) bool {
	if len(s) != 64 || strings.ToLower(s) != s { return false }
	_, err := hex.DecodeString(s)
	return err == nil
}

func (j *AtomicJournal) hit(point string) error {
	if j.failpoint != nil { return j.failpoint(point) }
	return nil
}

func journalWriteSync(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil { return err }
	if _, err = f.Write(data); err != nil { _ = f.Close(); return err }
	if err = f.Sync(); err != nil { _ = f.Close(); return err }
	return f.Close()
}

func journalSyncDir(path string) error {
	f, err := os.Open(path)
	if err != nil { return err }
	defer f.Close()
	return f.Sync()
}

func (j *AtomicJournal) readHeadLocked() (string, error) {
	data, err := os.ReadFile(filepath.Join(j.root, "HEAD"))
	if os.IsNotExist(err) { return "", nil }
	if err != nil { return "", err }
	tip := strings.TrimSpace(string(data))
	if !journalHash(tip) { return "", ErrAtomicJournalCorrupt }
	return tip, nil
}

 // isAncestorLocked proves that ancestor is on the committed ParentTip chain
 // ending at tip. A valid-looking hash alone is not proof of a common fork point.
 func (j *AtomicJournal) isAncestorLocked(ancestor, tip string) (bool, error) {
 	if !journalHash(ancestor) || !journalHash(tip) { return false, ErrAtomicJournalCorrupt }
 	seen := make(map[string]struct{})
 	for steps := 0; steps < 10_000_000; steps++ {
 		if tip == ancestor { return true, nil }
 		if _, exists := seen[tip]; exists { return false, ErrAtomicJournalCorrupt }
 		seen[tip] = struct{}{}
 		data, err := readJournalBounded(filepath.Join(j.root, "generation-"+tip, "record.json"), 64*1024)
 		if err != nil { return false, errors.Join(ErrAtomicJournalCorrupt, err) }
 		var record AtomicCommitRecord
 		if err := json.Unmarshal(data, &record); err != nil || record.Version != 1 || record.NewTip != tip {
 			return false, ErrAtomicJournalCorrupt
 		}
 		if record.ParentTip == "" { return false, nil }
 		if !journalHash(record.ParentTip) { return false, ErrAtomicJournalCorrupt }
 		tip = record.ParentTip
 	}
 	return false, ErrAtomicJournalCorrupt
 }

// CommitPair atomically publishes the BTC snapshot and EVM descriptor under
// one durable HEAD record. EVM trie nodes may be precommitted as unreachable
// data; neither domain is canonical until HEAD points at this generation.
func (j *AtomicJournal) CommitPair(expectedParent, newTip string, bitcoin, evmDescriptor []byte, evmRoot, profileFingerprint string) error {
	return j.commitPair(expectedParent, "", newTip, bitcoin, evmDescriptor, evmRoot, profileFingerprint)
}

// CommitReorgPair publishes a fully replayed heavier branch. bitcoin and
// evmDescriptor must have been rebuilt from the declared common fork point;
// HEAD compare-and-swap still protects against a concurrently changed tip.
func (j *AtomicJournal) CommitReorgPair(expectedCurrentTip, commonAncestor, newTip string, currentWork, candidateWork *big.Int, bitcoin, evmDescriptor []byte, evmRoot, profileFingerprint string) error {
	// Require a strictly heavier fully replayed branch before publication.
	if !journalHash(commonAncestor) || currentWork == nil || candidateWork == nil || candidateWork.Cmp(currentWork) <= 0 { return errors.New("invalid or non-heavier reorganization candidate") }
	return j.commitPair(expectedCurrentTip, commonAncestor, newTip, bitcoin, evmDescriptor, evmRoot, profileFingerprint)
}

func (j *AtomicJournal) commitPair(expectedParent, forkPoint, newTip string, bitcoin, evmDescriptor []byte, evmRoot, profileFingerprint string) error {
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
	if err != nil { return err }
	if current != expectedParent { return ErrAtomicParentMismatch }
	if current == newTip { return errors.New("new canonical tip already published") }
	if forkPoint != "" {
		ancestor, ancestryErr := j.isAncestorLocked(forkPoint, current)
		if ancestryErr != nil { return ancestryErr }
		if !ancestor { return errors.New("reorganization fork point is not an ancestor of the current canonical tip") }
	}

	final := filepath.Join(j.root, "generation-"+newTip)
	if _, err := os.Stat(final); err == nil { return errors.New("atomic generation already exists") } else if !os.IsNotExist(err) { return err }
	stage := filepath.Join(j.root, ".stage-"+newTip)
	if err := os.Mkdir(stage, 0700); err != nil { return err }
	defer os.RemoveAll(stage)

	record := AtomicCommitRecord{Version: 1, ParentTip: expectedParent, ForkPoint: forkPoint, NewTip: newTip,
		BitcoinSHA256: journalDigest(bitcoin), EVMSHA256: journalDigest(evmDescriptor),
		EVMStateRoot: "0x"+strings.TrimPrefix(evmRoot, "0x"), ProfileFingerprint: profileFingerprint}
	manifest, err := json.Marshal(record)
	if err != nil { return err }

	for _, item := range []struct{name string; data []byte; point string}{
		{"bitcoin.snapshot", bitcoin, "bitcoin_fsync"},
		{"evm.descriptor", evmDescriptor, "evm_fsync"},
		{"record.json", manifest, "record_fsync"},
	} {
		if err := journalWriteSync(filepath.Join(stage, item.name), item.data); err != nil { return err }
		if err := j.hit(item.point); err != nil { return err }
	}
	if err := journalSyncDir(stage); err != nil { return err }
	if err := j.hit("stage_dir_fsync"); err != nil { return err }
	if err := os.Rename(stage, final); err != nil { return err }
	if err := journalSyncDir(j.root); err != nil { return err }
	if err := j.hit("generation_rename_fsync"); err != nil { return err }

	tmp := filepath.Join(j.root, ".HEAD.tmp")
	_ = os.Remove(tmp)
	if err := journalWriteSync(tmp, []byte(newTip+"\n")); err != nil { return err }
	if err := j.hit("head_temp_fsync"); err != nil { return err }
	if err := os.Rename(tmp, filepath.Join(j.root, "HEAD")); err != nil { return err }
	if err := j.hit("head_rename"); err != nil { return err }
	return journalSyncDir(j.root)
}

// ReadCanonical follows only HEAD and validates the paired payload digests.
// Incomplete stage directories and unreferenced generations are never canonical.
func (j *AtomicJournal) ReadCanonical() (AtomicCommitRecord, []byte, []byte, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	tip, err := j.readHeadLocked()
	if err != nil { return AtomicCommitRecord{}, nil, nil, err }
	if tip == "" { return AtomicCommitRecord{}, nil, nil, os.ErrNotExist }
	dir := filepath.Join(j.root, "generation-"+tip)
	recordBytes, err := readJournalBounded(filepath.Join(dir, "record.json"), 64*1024)
	if err != nil { return AtomicCommitRecord{}, nil, nil, err }
	var record AtomicCommitRecord
	if err := json.Unmarshal(recordBytes, &record); err != nil { return AtomicCommitRecord{}, nil, nil, ErrAtomicJournalCorrupt }
	btc, err := readJournalBounded(filepath.Join(dir, "bitcoin.snapshot"), 1<<30)
	if err != nil { return AtomicCommitRecord{}, nil, nil, err }
	evm, err := readJournalBounded(filepath.Join(dir, "evm.descriptor"), 1<<20)
	if err != nil { return AtomicCommitRecord{}, nil, nil, err }
	if record.Version != 1 || record.NewTip != tip || !journalHash(record.BitcoinSHA256) ||
		!journalHash(record.EVMSHA256) || journalDigest(btc) != record.BitcoinSHA256 ||
		journalDigest(evm) != record.EVMSHA256 || !journalHash(strings.TrimPrefix(record.EVMStateRoot, "0x")) ||
		!journalHash(record.ProfileFingerprint) {
		return AtomicCommitRecord{}, nil, nil, ErrAtomicJournalCorrupt
	}
	var descriptor StateSnapshotDescriptor
	if err := json.Unmarshal(evm, &descriptor); err != nil || descriptor.Version != 1 ||
		descriptor.Root.Hex() != record.EVMStateRoot {
		return AtomicCommitRecord{}, nil, nil, ErrAtomicJournalCorrupt
	}
	return record, btc, evm, nil
}

func readJournalBounded(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil { return nil, err }
	data, readErr := io.ReadAll(io.LimitReader(f, max+1))
	closeErr := f.Close()
	if readErr != nil { return nil, readErr }
	if closeErr != nil { return nil, closeErr }
	if int64(len(data)) > max { return nil, ErrAtomicJournalCorrupt }
	return data, nil
}

func (j *AtomicJournal) Recover() (AtomicCommitRecord, []byte, []byte, error) {
	// Recovery never guesses among orphaned generations. The sole durable
	// commit record is HEAD; validate and reopen exactly what it names.
	return j.ReadCanonical()
}

