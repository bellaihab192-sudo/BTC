#!/usr/bin/env python3
"""Add a shared EVM validation hook to the materialized V31 native consensus path."""
from pathlib import Path
import sys

root = Path(sys.argv[1])
types_path = root / "internal/core/types.go"
replay_path = root / "internal/core/replay.go"
candidate_path = root / "internal/core/candidate_block.go"
test_path = root / "internal/core/evm_consensus_transition_test.go"

types = types_path.read_text()
signature = "func (c *Chain) AddBlock(b Block) error {"
replacement = """func (c *Chain) AddBlock(b Block) error {
	return c.AddBlockWithEVM(b, nil)
}

// AddBlockWithEVM validates an EVM extension through the caller-supplied
// deterministic validator. The callback runs only after all native BTC
// consensus checks have succeeded and before any canonical receiver mutation.
// The callback must be side-effect-free with respect to canonical publication;
// callers publish the resulting paired candidate through the durable journal.
func (c *Chain) AddBlockWithEVM(b Block, validateEVM func(Block, *Chain) error) error {"""
if "func (c *Chain) AddBlockWithEVM(" not in types:
    if types.count(signature) != 1:
        raise SystemExit("AddBlock declaration anchor not found")
    types = types.replace(signature, replacement, 1)

guard = """	// A header commitment alone is not proof of EVM execution. Reject it until
	// deterministic EVM validation and state transition are wired into AddBlock.
	if b.EVM != nil {
		return errors.New("EVM commitment rejected: consensus execution is not configured")
	}
"""
guard_new = """	// Legacy callers cannot validate EVM commitments. The explicit hook is
	// required for every EVM-bearing block; profile-aware callers also invoke
	// it on empty EVM blocks to enforce activation-height rules.
	if b.EVM != nil && validateEVM == nil {
		return errors.New("EVM commitment rejected: consensus execution is not configured")
	}
"""
if guard in types:
    types = types.replace(guard, guard_new, 1)
elif guard_new not in types:
    raise SystemExit("fail-closed EVM guard anchor not found")

apply_anchor = """	if c.AMMPools == nil {
		c.AMMPools = make(map[string]AMMPoolRegistration)
	}
"""
apply_new = """	// Build the complete native BTC candidate from the already validated
	// working UTXO/fee state. The callback receives this isolated post-block
	// view, not the canonical parent, so it can persist the exact BTC snapshot
	// paired with the EVM trie before canonical publication.
	candidate := *c
	candidate.UTXOs = working
	candidate.Issued = c.Issued + expected
	candidate.AMMFeeAccrued = feeAccrued
	candidate.AMMFeeClaims = feeClaims
	candidate.AMMFeeRemainder = feeRemainder
	candidate.AMMPools = make(map[string]AMMPoolRegistration, len(c.AMMPools)+len(seenAMMPoolIDs))
	for id, pool := range c.AMMPools { candidate.AMMPools[id] = pool }
	for _, tx := range b.Transactions[1:] {
		if tx.AMMAction == "pool_create" {
			candidate.AMMPools[tx.AMMPoolID] = AMMPoolRegistration{ID: tx.AMMPoolID, Asset0: tx.AMMAsset0, Asset1: tx.AMMAsset1, FeeBPS: tx.AMMFeeBPS, TxID: tx.ID, Height: b.Height}
		}
	}
	candidateBlock := b
	candidateBlock.Transactions = append([]Transaction(nil), b.Transactions...)
	candidateBlock.Transactions[0] = cb
	candidate.Blocks = append(append([]Block(nil), c.Blocks...), candidateBlock)
	if validateEVM != nil {
		if err := validateEVM(candidateBlock, &candidate); err != nil {
			return fmt.Errorf("EVM consensus validation: %w", err)
		}
	}
	if c.AMMPools == nil {
		c.AMMPools = make(map[string]AMMPoolRegistration)
	}
"""
if "validateEVM(candidateBlock, &candidate)" not in types:
	if types.count(apply_anchor) != 1:
		raise SystemExit("native-state publication anchor not found")
	types = types.replace(apply_anchor, apply_new, 1)
types_path.write_text(types)

replay = replay_path.read_text()
if "func ReplayCanonicalWithEVM(" not in replay:
    replay = replay.replace(
        "func ReplayCanonical(blocks []Block, difficulty int) (*Chain, error) {",
        """func ReplayCanonical(blocks []Block, difficulty int) (*Chain, error) {
	return ReplayCanonicalWithEVM(blocks, difficulty, nil)
}

// ReplayCanonicalWithEVM replays one complete branch through the same
// per-block EVM validator used by AddBlockWithEVM. The caller owns paired
// durable publication after the full branch and cumulative work are checked.
func ReplayCanonicalWithEVM(blocks []Block, difficulty int, validateEVM func(Block, *Chain) error) (*Chain, error) {""", 1)
    replay = replay.replace("if err := fresh.AddBlock(blocks[i]); err != nil {",
                            "if err := fresh.AddBlockWithEVM(blocks[i], validateEVM); err != nil {", 1)
replay_path.write_text(replay)

candidate = candidate_path.read_text()
if "func (c *Chain) CandidateBlockWithEVM(" not in candidate:
    candidate = candidate.replace(
        "func (c *Chain) CandidateBlock(b Block) (*Chain, error) {",
        """func (c *Chain) CandidateBlock(b Block) (*Chain, error) {
	return c.CandidateBlockWithEVM(b, nil)
}

// CandidateBlockWithEVM creates an isolated native candidate and validates its
// EVM extension through the exact same callback contract used by replay.
func (c *Chain) CandidateBlockWithEVM(b Block, validateEVM func(Block, *Chain) error) (*Chain, error) {""", 1)
    candidate = candidate.replace("if err := candidate.AddBlock(b); err != nil {",
                                  "if err := candidate.AddBlockWithEVM(b, validateEVM); err != nil {", 1)
candidate_path.write_text(candidate)

test_path.write_text("""package core

import (
	"errors"
	"testing"
)

func TestAddBlockWithEVMInvokesValidatorBeforeCanonicalMutation(t *testing.T) {
	canonical := NewGenesis(1)
	miner := NewGenesis(1)
	block, err := miner.MineAt("btc-test-miner", nil, 1)
	if err != nil { t.Fatal(err) }
	beforeHeight, beforeIssued, beforeTip := len(canonical.Blocks), canonical.Issued, canonical.Blocks[0].Hash
	called := false
	wantErr := errors.New("deliberate EVM candidate rejection")
	err = canonical.AddBlockWithEVM(block, func(got Block, candidate *Chain) error {
		called = true
		if got.Hash != block.Hash || candidate.Blocks[len(candidate.Blocks)-1].Hash != block.Hash || candidate.Blocks[len(candidate.Blocks)-2].Hash != beforeTip || candidate.Issued <= beforeIssued {
			t.Fatal("validator did not receive the complete post-block BTC candidate")
		}
		return wantErr
	})
	if !errors.Is(err, wantErr) { t.Fatalf("expected validator error, got %v", err) }
	if !called { t.Fatal("EVM validator was not called") }
	if len(canonical.Blocks) != beforeHeight || canonical.Issued != beforeIssued || canonical.Blocks[0].Hash != beforeTip {
		t.Fatal("rejected EVM candidate mutated canonical BTC state")
	}
}

func TestAddBlockWithEVMCallsValidatorForEmptyEVMBlock(t *testing.T) {
	canonical := NewGenesis(1)
	miner := NewGenesis(1)
	block, err := miner.MineAt("btc-test-miner", nil, 1)
	if err != nil { t.Fatal(err) }
	called := false
	if err := canonical.AddBlockWithEVM(block, func(got Block, candidate *Chain) error {
		called = true
		if got.EVM != nil { t.Fatal("expected empty EVM extension in pre-activation test") }
		if len(candidate.Blocks) != 2 || candidate.Blocks[1].Hash != got.Hash { t.Fatal("validator did not receive post-block candidate") }
		return nil
	}); err != nil { t.Fatal(err) }
	if !called { t.Fatal("profile validator must run even when the EVM transaction list is empty") }
}

func TestLegacyAddBlockStillRejectsEVMCommitment(t *testing.T) {
	chain := NewGenesis(1)
	miner := NewGenesis(1)
	block, err := miner.MineAt("btc-test-miner", nil, 1)
	if err != nil { t.Fatal(err) }
	block.EVM = &EVMBlockCommitment{Version: 1}
	block.Hash = blockHash(block)
	for !HasWork(block.Hash, chain.ExpectedDifficulty(block.Height)) {
		block.Nonce++
		block.Hash = blockHash(block)
	}
	if err := chain.AddBlock(block); err == nil {
		t.Fatal("legacy AddBlock accepted an EVM block without an execution validator")
	}
}
""")
print("installed shared AddBlock, replay, and candidate EVM validation hooks")
