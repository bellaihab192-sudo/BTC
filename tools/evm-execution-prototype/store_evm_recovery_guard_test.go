package execution_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitcoin-core-v3/internal/core"
	"bitcoin-core-v3/internal/store"
)

// This regression test protects node restart behavior: an EVM commitment must
// not be silently skipped or cause Load to fall back to a fresh Genesis while
// AddBlock still has its fail-closed consensus guard.
func TestStoreLoadFailsClosedOnEVMBlockWithoutResettingPersistedHistory(t *testing.T) {
	chain := core.NewGenesis(0)
	genesis := chain.Blocks[0]
	block := core.Block{
		NetworkID: core.NetworkID,
		Height: 1,
		Timestamp: genesis.Timestamp + 1,
		PrevHash: genesis.Hash,
		EVM: &core.EVMBlockCommitment{
			Version: 1,
			StateRoot: "0x01",
			TransactionsRoot: "0x02",
			ReceiptsRoot: "0x03",
			LogsBloom: "0x04",
		},
	}
	block.Hash = ""
	raw, err := json.Marshal(block)
	if err != nil { t.Fatal(err) }
	block.Hash = core.DoubleHash(raw)
	chain.Blocks = append(chain.Blocks, block)

	path := filepath.Join(t.TempDir(), "chain.json")
	if err := store.Save(path, chain); err != nil { t.Fatal(err) }
	before, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }

	_, err = store.Load(path, 0)
	if err == nil || !strings.Contains(err.Error(), "EVM commitment rejected: consensus execution is not configured") {
		t.Fatalf("expected fail-closed EVM replay error, got %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	if string(after) != string(before) {
		t.Fatal("failed recovery modified or reset the persisted canonical history")
	}
}
