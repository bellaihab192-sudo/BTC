package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNilEVMCommitmentPreservesLegacyBlockEncoding(t *testing.T) {
	chain := NewGenesis(1)
	block := chain.Blocks[0]
	before, err := json.Marshal(block)
	if err != nil { t.Fatal(err) }
	if strings.Contains(string(before), `"evm"`) {
		t.Fatal("nil EVM commitment must be omitted from legacy encoding")
	}
	if got := blockHash(block); got != block.Hash {
		t.Fatalf("legacy block hash changed: got %s want %s", got, block.Hash)
	}
}

func TestAddBlockRejectsEVMCommitmentWithoutMutatingBTCState(t *testing.T) {
	canonical := NewGenesis(1)
	miner := NewGenesis(1)
	block, err := miner.MineAt("btc-evm-guard-test", nil, canonical.Blocks[0].Timestamp+1)
	if err != nil { t.Fatal(err) }
	block.EVM = &EVMBlockCommitment{Version: 1, StateRoot: strings.Repeat("0", 64)}
	for {
		block.Hash = blockHash(block)
		if HasWork(block.Hash, canonical.ExpectedDifficulty(block.Height)) { break }
		block.Nonce++
	}
	before, err := json.Marshal(canonical)
	if err != nil { t.Fatal(err) }
	err = canonical.AddBlock(block)
	if err == nil || !strings.Contains(err.Error(), "EVM commitment rejected") {
		t.Fatalf("expected fail-closed EVM rejection, got %v", err)
	}
	after, err := json.Marshal(canonical)
	if err != nil { t.Fatal(err) }
	if string(before) != string(after) {
		t.Fatal("rejected EVM block mutated canonical BTC state")
	}
}
