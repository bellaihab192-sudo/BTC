package execution

import (
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethdb/leveldb"
	"github.com/ethereum/go-ethereum/triedb"
	"github.com/holiman/uint256"
)

// This test closes and reopens the actual on-disk LevelDB trie database.
// It verifies persistence beyond the lifetime of one StateDB/cache instance.
func TestCommitCandidateSurvivesDatabaseReopen(t *testing.T) {
	path := t.TempDir() + "/evm-state"
	disk, err := leveldb.New(path, 16, 16, "evm-test", false)
	if err != nil {
		t.Fatalf("open disk database: %v", err)
	}
	db := rawdb.NewDatabase(disk)
	trieDB := triedb.NewDatabase(db, nil)
	stateDB := state.NewDatabase(trieDB, nil)

	parent, err := state.New(types.EmptyRootHash, stateDB)
	if err != nil {
		t.Fatalf("open parent state: %v", err)
	}
	candidate := parent.Copy()
	account := common.HexToAddress("0x00000000000000000000000000000000000000b2")
	candidate.SetBalance(account, uint256.NewInt(987654321), tracing.BalanceChangeUnspecified)
	expectedRoot := candidate.IntermediateRoot(false)

	root, err := CommitCandidate(candidate, stateDB, 42, false)
	if err != nil {
		t.Fatalf("commit candidate: %v", err)
	}
	if root != expectedRoot {
		t.Fatalf("committed root mismatch: got %s want %s", root, expectedRoot)
	}
	if err := trieDB.Close(); err != nil {
		t.Fatalf("close trie database: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close disk database: %v", err)
	}

	reopenedDisk, err := leveldb.New(path, 16, 16, "evm-test", false)
	if err != nil {
		t.Fatalf("reopen disk database: %v", err)
	}
	reopenedDB := rawdb.NewDatabase(reopenedDisk)
	defer reopenedDB.Close()
	reopenedTrie := triedb.NewDatabase(reopenedDB, nil)
	defer reopenedTrie.Close()
	reopenedStateDB := state.NewDatabase(reopenedTrie, nil)

	reopened, err := state.New(root, reopenedStateDB)
	if err != nil {
		t.Fatalf("reopen committed state root: %v", err)
	}
	if got := reopened.GetBalance(account); got.Cmp(uint256.NewInt(987654321)) != 0 {
		t.Fatalf("reopened balance mismatch: got %s", got)
	}
	if got := reopened.IntermediateRoot(false); got != root {
		t.Fatalf("reopened root mismatch: got %s want %s", got, root)
	}
}
