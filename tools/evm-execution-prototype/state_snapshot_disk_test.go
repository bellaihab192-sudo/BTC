package execution

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethdb/leveldb"
	"github.com/ethereum/go-ethereum/triedb"
	"github.com/holiman/uint256"
)

func openDiskStateDatabase(t *testing.T, path string) (state.Database, func()) {
	t.Helper()
	disk, err := leveldb.New(path, 16, 16, "evm-state-recovery-test", false)
	if err != nil { t.Fatalf("open LevelDB: %v", err) }
	raw := rawdb.NewDatabase(disk)
	trie := triedb.NewDatabase(raw, nil)
	return state.NewDatabase(trie, nil), func() {
		if err := trie.Close(); err != nil { t.Errorf("close trie database: %v", err) }
		if err := raw.Close(); err != nil { t.Errorf("close raw database: %v", err) }
	}
}

func TestStateSnapshotDescriptorSurvivesFullDiskDatabaseRestart(t *testing.T) {
	rootDir := t.TempDir()
	dbPath := filepath.Join(rootDir, "geth-trie")
	descriptorPath := filepath.Join(rootDir, "canonical-evm-root.json")
	account := common.HexToAddress("0x00000000000000000000000000000000000000d4")
	var wantRoot common.Hash

	db, closeDB := openDiskStateDatabase(t, dbPath)
	parent, err := state.New(types.EmptyRootHash, db)
	if err != nil { t.Fatal(err) }
	candidate := parent.Copy()
	candidate.SetBalance(account, uint256.NewInt(7654321), tracing.BalanceChangeUnspecified)
	descriptor, root, err := PersistStateSnapshot(candidate, db, 1234, false)
	if err != nil { t.Fatal(err) }
	wantRoot = root
	file, err := os.OpenFile(descriptorPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil { t.Fatal(err) }
	if _, err := file.Write(descriptor); err != nil { t.Fatal(err) }
	if err := file.Sync(); err != nil { t.Fatal(err) }
	if err := file.Close(); err != nil { t.Fatal(err) }
	closeDB()

	// Reopen the physical LevelDB directory in a fresh database/trie instance.
	reopenedDB, closeReopened := openDiskStateDatabase(t, dbPath)
	defer closeReopened()
	savedDescriptor, err := os.ReadFile(descriptorPath)
	if err != nil { t.Fatal(err) }
	reopened, metadata, err := OpenStateSnapshot(savedDescriptor, reopenedDB)
	if err != nil { t.Fatalf("reopen persisted root after restart: %v", err) }
	if metadata.BlockNumber != 1234 || metadata.Root != wantRoot { t.Fatal("recovered descriptor metadata mismatch") }
	if got := reopened.GetBalance(account); got.Cmp(uint256.NewInt(7654321)) != 0 {
		t.Fatalf("recovered balance %s does not match committed value", got)
	}
	if got := reopened.IntermediateRoot(false); got != wantRoot { t.Fatalf("recovered root %s != %s", got, wantRoot) }

	// A malformed descriptor must not be accepted as a canonical root pointer.
	bad, _ := json.Marshal(StateSnapshotDescriptor{Version: 99, BlockNumber: 1234, Root: wantRoot})
	if _, _, err := OpenStateSnapshot(bad, reopenedDB); err == nil { t.Fatal("unsupported descriptor version accepted") }
}
