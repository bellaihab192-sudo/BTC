package core

import (
	"encoding/json"
	"errors"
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


func makeEVMGuardTestBlock(t *testing.T, chain *Chain) Block {
	t.Helper()
	miner := NewGenesis(chain.Difficulty)
	block, err := miner.MineAt("btc-evm-admission-test", nil, chain.Blocks[len(chain.Blocks)-1].Timestamp+1)
	if err != nil { t.Fatal(err) }
	block.Height = uint64(len(chain.Blocks))
	block.PrevHash = chain.Blocks[len(chain.Blocks)-1].Hash
	block.EVM = &EVMBlockCommitment{Version: 1, StateRoot: strings.Repeat("1", 64)}
	for {
		block.Hash = blockHash(block)
		if HasWork(block.Hash, chain.ExpectedDifficulty(block.Height)) { return block }
		block.Nonce++
	}
}

func TestAddBlockWithEVMValidatorPublishesOnlyAfterCallbackSucceeds(t *testing.T) {
	canonical := NewGenesis(1)
	block := makeEVMGuardTestBlock(t, canonical)
	called := false
	if err := canonical.AddBlockWithEVMValidator(block, func(candidate *Chain, got Block) error {
		called = true
		if got.Hash != block.Hash || len(candidate.Blocks) != 2 || candidate.Blocks[1].EVM == nil {
			t.Fatal("validator did not receive the fully validated isolated BTC candidate")
		}
		if candidate.Issued <= canonical.Issued || len(candidate.UTXOs) <= len(canonical.UTXOs) {
			t.Fatal("candidate BTC state does not include the validated block transition")
		}
		return nil
	}); err != nil {
		t.Fatalf("EVM admission callback should authorize the candidate: %v", err)
	}
	if !called || len(canonical.Blocks) != 2 || canonical.Blocks[1].Hash != block.Hash {
		t.Fatal("validated candidate was not published to canonical BTC state")
	}
}

func TestAddBlockWithEVMValidatorFailureLeavesCanonicalStateUntouched(t *testing.T) {
	canonical := NewGenesis(1)
	block := makeEVMGuardTestBlock(t, canonical)
	before, err := json.Marshal(canonical)
	if err != nil { t.Fatal(err) }
	wantErr := errors.New("paired EVM journal rejected candidate")
	err = canonical.AddBlockWithEVMValidator(block, func(candidate *Chain, got Block) error {
		if len(candidate.Blocks) != 2 { t.Fatal("callback did not receive candidate block") }
		return wantErr
	})
	if !errors.Is(err, wantErr) { t.Fatalf("got %v, want callback error", err) }
	after, err := json.Marshal(canonical)
	if err != nil { t.Fatal(err) }
	if string(before) != string(after) { t.Fatal("failed EVM callback mutated canonical BTC state") }
}
