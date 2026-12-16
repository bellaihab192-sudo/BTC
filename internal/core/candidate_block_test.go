package core

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestCandidateBlockDoesNotMutateCanonicalChain(t *testing.T) {
	parent := NewGenesis(1)
	before, err := json.Marshal(parent)
	if err != nil { t.Fatal(err) }
	miner := NewGenesis(1)
	block, err := miner.MineAt("btc-candidate-test", nil, miner.MedianPastTime()+1)
	if err != nil { t.Fatal(err) }
	candidate, err := parent.CandidateBlock(block)
	if err != nil { t.Fatalf("candidate transition: %v", err) }
	after, err := json.Marshal(parent)
	if err != nil { t.Fatal(err) }
	if !bytes.Equal(before, after) { t.Fatal("candidate construction mutated canonical chain") }
	if len(candidate.Blocks) != len(parent.Blocks)+1 { t.Fatal("candidate did not contain exactly one additional block") }
	if candidate.Blocks[len(candidate.Blocks)-1].Hash != block.Hash { t.Fatal("candidate tip mismatch") }
}

func TestCandidateBlockFailureLeavesCanonicalChainUntouched(t *testing.T) {
	chain := NewGenesis(1)
	before, err := json.Marshal(chain)
	if err != nil { t.Fatal(err) }
	invalid := Block{NetworkID: NetworkID, Height: 1, PrevHash: chain.Blocks[0].Hash}
	if _, err := chain.CandidateBlock(invalid); err == nil { t.Fatal("expected invalid candidate rejection") }
	after, err := json.Marshal(chain)
	if err != nil { t.Fatal(err) }
	if !bytes.Equal(before, after) { t.Fatal("failed candidate mutated canonical chain") }
}

func TestAddBlockPublishesValidatedCandidate(t *testing.T) {
	chain := NewGenesis(1)
	block, err := chain.MineAt("btc-atomic-publish", nil, chain.MedianPastTime()+1)
	if err != nil { t.Fatal(err) }
	if len(chain.Blocks) != 2 || chain.Blocks[1].Hash != block.Hash { t.Fatal("AddBlock did not publish candidate") }
}
