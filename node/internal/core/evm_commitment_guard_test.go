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

func makeMixedEVMGuardTestBranch(t *testing.T, canonical *Chain) []Block {
	t.Helper()
	encoded, err := json.Marshal(canonical)
	if err != nil {
		t.Fatal(err)
	}
	miner := new(Chain)
	if err := json.Unmarshal(encoded, miner); err != nil {
		t.Fatal(err)
	}
	first, err := miner.MineAt("btc-branch-admission-test", nil, canonical.Blocks[len(canonical.Blocks)-1].Timestamp+1)
	if err != nil {
		t.Fatal(err)
	}
	second, err := miner.MineAt("btc-branch-admission-test", nil, first.Timestamp+1)
	if err != nil {
		t.Fatal(err)
	}
	second.EVM = &EVMBlockCommitment{Version: 1, StateRoot: strings.Repeat("1", 64)}
	for {
		second.Hash = blockHash(second)
		if HasWork(second.Hash, miner.ExpectedDifficulty(second.Height)) {
			break
		}
		second.Nonce++
	}
	return []Block{first, second}
}

func TestAddBranchWithEVMValidatorCallsOnceForCompleteBranch(t *testing.T) {
	canonical := NewGenesis(1)
	branch := makeMixedEVMGuardTestBranch(t, canonical)
	calls := 0
	err := canonical.AddBranchWithEVMValidator(branch, func(candidate *Chain, got []Block) error {
		calls++
		if len(got) != 2 || len(candidate.Blocks) != 3 {
			t.Fatalf("validator did not receive complete branch: branch=%d candidate=%d", len(got), len(candidate.Blocks))
		}
		if got[0].EVM != nil || got[1].EVM == nil {
			t.Fatal("expected a native block followed by an EVM-bearing block")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("complete branch should be admitted: %v", err)
	}
	if calls != 1 || len(canonical.Blocks) != 3 {
		t.Fatalf("branch publication mismatch: callback calls=%d canonical blocks=%d", calls, len(canonical.Blocks))
	}
}

func TestAddBranchWithEVMValidatorFailureLeavesCanonicalStateUntouched(t *testing.T) {
	canonical := NewGenesis(1)
	branch := makeMixedEVMGuardTestBranch(t, canonical)
	before, err := json.Marshal(canonical)
	if err != nil {
		t.Fatal(err)
	}
	wantErr := errors.New("paired branch journal rejected")
	calls := 0
	err = canonical.AddBranchWithEVMValidator(branch, func(candidate *Chain, got []Block) error {
		calls++
		if len(got) != 2 || len(candidate.Blocks) != 3 {
			t.Fatal("callback did not receive the full isolated branch")
		}
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("got %v, want callback error", err)
	}
	after, err := json.Marshal(canonical)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || string(before) != string(after) {
		t.Fatal("failed branch validation changed canonical BTC state or callback count")
	}
}

func TestAddBranchWithEVMValidatorRejectsWithoutCallback(t *testing.T) {
	canonical := NewGenesis(1)
	branch := makeMixedEVMGuardTestBranch(t, canonical)
	before, err := json.Marshal(canonical)
	if err != nil {
		t.Fatal(err)
	}
	err = canonical.AddBranchWithEVMValidator(branch, nil)
	if err == nil || !strings.Contains(err.Error(), "atomic branch execution is not configured") {
		t.Fatalf("expected fail-closed branch rejection, got %v", err)
	}
	after, err := json.Marshal(canonical)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("unvalidated EVM branch mutated canonical BTC state")
	}
}


func TestAddBlockWithEVMValidatorAlsoReceivesNativeBlock(t *testing.T) {
	canonical := NewGenesis(1)
	miner := NewGenesis(1)
	block, err := miner.MineAt("btc-pre-evm-test", nil, canonical.Blocks[0].Timestamp+1)
	if err != nil {
		t.Fatal(err)
	}
	if block.EVM != nil {
		t.Fatal("fixture unexpectedly contains EVM commitment")
	}
	calls := 0
	if err := canonical.AddBlockWithEVMValidator(block, func(candidate *Chain, got Block) error {
		calls++
		if got.Hash != block.Hash || len(candidate.Blocks) != 2 {
			t.Fatal("paired callback did not receive the validated native candidate")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(canonical.Blocks) != 2 {
		t.Fatalf("native paired admission mismatch: callback calls=%d height=%d", calls, len(canonical.Blocks)-1)
	}
}

func TestAddBranchWithEVMValidatorAlsoReceivesNativeOnlyBranch(t *testing.T) {
	canonical := NewGenesis(1)
	miner := NewGenesis(1)
	for i := 0; i < 2; i++ {
		if _, err := miner.MineAt("btc-pre-evm-branch", nil, miner.Blocks[len(miner.Blocks)-1].Timestamp+1); err != nil {
			t.Fatal(err)
		}
	}
	branch := append([]Block(nil), miner.Blocks[1:]...)
	calls := 0
	if err := canonical.AddBranchWithEVMValidator(branch, func(candidate *Chain, got []Block) error {
		calls++
		if len(got) != 2 || len(candidate.Blocks) != 3 || got[0].EVM != nil || got[1].EVM != nil {
			t.Fatal("paired callback did not receive complete native-only branch")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(canonical.Blocks) != 3 {
		t.Fatalf("native branch paired admission mismatch: callback calls=%d height=%d", calls, len(canonical.Blocks)-1)
	}
}
