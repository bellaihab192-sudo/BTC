package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitcoin-core-v3/internal/core"
)

func TestLoadFailsClosedOnEVMCommitmentWithoutResettingCanonicalFile(t *testing.T) {
	chain := core.NewGenesis(0)
	genesis := chain.Blocks[0]
	height := uint64(1)
	coinbase := core.Transaction{
		CoinbaseHeight: height,
		Outputs: []core.TxOutput{{Value: core.Reward(height), Address: "btc-evm-store-recovery-guard"}},
	}
	coinbase.RefreshID()
	block := core.Block{
		NetworkID: core.NetworkID,
		Height: height,
		Timestamp: genesis.Timestamp + 1,
		PrevHash: genesis.Hash,
		Transactions: []core.Transaction{coinbase},
		EVM: &core.EVMBlockCommitment{Version: 1, StateRoot: strings.Repeat("0", 64)},
	}
	block.Hash = ""
	encoded, err := json.Marshal(block)
	if err != nil { t.Fatal(err) }
	block.Hash = core.DoubleHash(encoded)
	chain.Blocks = append(chain.Blocks, block)

	path := filepath.Join(t.TempDir(), "chain.json")
	if err := Save(path, chain); err != nil { t.Fatal(err) }
	before, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }

	_, err = Load(path, 0)
	if err == nil || !strings.Contains(err.Error(), "EVM commitment rejected: consensus execution is not configured") {
		t.Fatalf("expected fail-closed replay error, got %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	if string(after) != string(before) {
		t.Fatal("failed replay modified the persisted canonical chain file")
	}
}
