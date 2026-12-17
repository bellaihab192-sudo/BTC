package core

import (
	"encoding/json"
	"testing"
)

// This regression test establishes the rollback contract required before EVM
// execution is added: a rejected candidate block must not publish any derived
// BTC/AMM state or append itself to canonical history.
func TestAddBlockRejectedCandidateLeavesCanonicalStateUnchanged(t *testing.T) {
	chain := NewGenesis(1)
	before, err := json.Marshal(chain)
	if err != nil {
		t.Fatal(err)
	}

	height := uint64(len(chain.Blocks))
	reward := Reward(height)
	cb := Transaction{
		CoinbaseHeight: height,
		Outputs:        []TxOutput{{Value: reward, Address: "btctest-miner"}},
	}
	cb.RefreshID()

	// Deliberately malformed transaction: the block hash and proof of work are
	// valid, but transaction validation must reject the candidate.
	bad := Transaction{
		Inputs:  []TxInput{{Previous: Outpoint{TxID: "missing", Index: 0}}},
		Outputs: []TxOutput{{Value: 1, Address: "btctest-recipient"}},
		ID:      "not-the-canonical-transaction-id",
	}
	b := Block{
		NetworkID:    NetworkID,
		Height:       height,
		Timestamp:    chain.MedianPastTime() + 1,
		PrevHash:     chain.Blocks[len(chain.Blocks)-1].Hash,
		Transactions: []Transaction{cb, bad},
	}
	for {
		b.Hash = blockHash(b)
		if HasWork(b.Hash, chain.ExpectedDifficulty(height)) {
			break
		}
		b.Nonce++
	}

	if err := chain.AddBlock(b); err == nil {
		t.Fatal("expected malformed candidate block to be rejected")
	}
	after, err := json.Marshal(chain)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("rejected candidate mutated canonical chain state\nbefore: %s\nafter:  %s", before, after)
	}
}
