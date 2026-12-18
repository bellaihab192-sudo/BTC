package execution

import (
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
)

func TestPersistentStateDatabaseReopensCommittedTrie(t *testing.T) {
	path := filepath.Join(t.TempDir(), "geth", "state")
	database, closeDatabase, err := OpenPersistentStateDatabase(path)
	if err != nil {
		t.Fatalf("open persistent EVM database: %v", err)
	}
	parent, err := state.New(types.EmptyRootHash, database)
	if err != nil {
		_ = closeDatabase()
		t.Fatalf("open empty parent state: %v", err)
	}
	descriptor, root, err := PersistStateSnapshot(parent, database, 0, false)
	if err != nil {
		_ = closeDatabase()
		t.Fatalf("persist initial state descriptor: %v", err)
	}
	if err := closeDatabase(); err != nil {
		t.Fatalf("close persistent EVM database: %v", err)
	}

	reopenedDatabase, closeReopened, err := OpenPersistentStateDatabase(path)
	if err != nil {
		t.Fatalf("reopen persistent EVM database: %v", err)
	}
	defer func() {
		if err := closeReopened(); err != nil {
			t.Errorf("close reopened EVM database: %v", err)
		}
	}()
	reopened, recovered, err := OpenStateSnapshot(descriptor, reopenedDatabase)
	if err != nil {
		t.Fatalf("reopen committed EVM trie: %v", err)
	}
	if recovered.Root != root || reopened == nil {
		t.Fatalf("recovered state mismatch: got %s want %s", recovered.Root, root)
	}
}
