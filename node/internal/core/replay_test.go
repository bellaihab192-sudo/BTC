package core

import (
	"reflect"
	"testing"
)

func TestReplayCanonicalRebuildsConsensusState(t *testing.T) {
	c := NewGenesis(1)
	for i := 0; i < 3; i++ {
		if _, err := c.MineAt("btcreplayminer", nil, int64(60*(i+1))); err != nil {
			t.Fatal(err)
		}
	}
	rebuilt, err := ReplayCanonical(c.Blocks, c.Difficulty)
	if err != nil {
		t.Fatalf("replay failed: %v", err)
	}
	if rebuilt.Issued != c.Issued || !reflect.DeepEqual(rebuilt.UTXOs, c.UTXOs) ||
		!reflect.DeepEqual(rebuilt.AMMPools, c.AMMPools) || len(rebuilt.Blocks) != len(c.Blocks) {
		t.Fatal("replayed chain state differs from original canonical state")
	}
}

func TestReplayCanonicalRejectsInvalidCandidateWithoutMutatingCurrent(t *testing.T) {
	current := NewGenesis(1)
	if _, err := current.MineAt("btccurrentminer", nil, 60); err != nil {
		t.Fatal(err)
	}
	beforeTip, beforeIssued := current.Blocks[len(current.Blocks)-1].Hash, current.Issued
	candidate := append([]Block(nil), current.Blocks...)
	bad := candidate[1]
	bad.Timestamp++
	candidate[1] = bad
	if _, err := ReplaceCanonical(current, candidate); err == nil {
		t.Fatal("invalid candidate chain accepted")
	}
	if _, err := ReplaceCanonical(current, current.Blocks); err == nil {
		t.Fatal("equal-work chain accepted as a replacement")
	}
	if current.Blocks[len(current.Blocks)-1].Hash != beforeTip || current.Issued != beforeIssued {
		t.Fatal("failed candidate changed active chain")
	}
}

func TestReplayCanonicalRejectsWrongGenesis(t *testing.T) {
	c := NewGenesis(1)
	bad := c.Blocks[0]
	bad.NetworkID = "other-network"
	if _, err := ReplayCanonical([]Block{bad}, 1); err == nil {
		t.Fatal("wrong genesis accepted")
	}
}
