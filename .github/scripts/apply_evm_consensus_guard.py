#!/usr/bin/env python3
"""Install a fail-closed guard until EVM execution is consensus-wired."""
from pathlib import Path
import sys

root = Path(sys.argv[1])
types = root / "internal/core/types.go"
source = types.read_text()
marker = '\tif b.Hash != blockHash(b) {\n\t\treturn fmt.Errorf("block %d hash mismatch: stored=%s calculated=%s", b.Height, b.Hash, blockHash(b))\n\t}\n'
guard = marker + '\t// A header commitment alone is not proof of EVM execution. Reject it until\n\t// deterministic EVM validation and state transition are wired into AddBlock.\n\tif b.EVM != nil {\n\t\treturn errors.New("EVM commitment rejected: consensus execution is not configured")\n\t}\n'
if guard not in source:
    if marker not in source:
        raise SystemExit("AddBlock hash-validation anchor not found; refusing unsafe patch")
    source = source.replace(marker, guard, 1)
    types.write_text(source)

test = root / "internal/core/evm_consensus_guard_test.go"
test.write_text("""package core

import (
    "bytes"
    "encoding/json"
    "strings"
    "testing"
)

func TestAddBlockRejectsUnvalidatedEVMCommitmentWithoutMutation(t *testing.T) {
    chain := NewGenesis(1)
    beforeState, err := json.Marshal(chain)
    if err != nil {
        t.Fatalf("marshal pre-state: %v", err)
    }
    beforeIssued := chain.Issued
    beforeHeight := len(chain.Blocks)

    height := uint64(len(chain.Blocks))
    coinbase := Transaction{CoinbaseHeight: height, Outputs: []TxOutput{{Value: Reward(height), Address: "btc-evm-guard-test"}}}
    coinbase.RefreshID()
    block := Block{
        NetworkID: NetworkID,
        Height: height,
        Timestamp: chain.MedianPastTime() + 1,
        PrevHash: chain.Blocks[len(chain.Blocks)-1].Hash,
        Transactions: []Transaction{coinbase},
        EVM: &EVMBlockCommitment{Version: 1, StateRoot: strings.Repeat("0", 64)},
    }
    for {
        block.Hash = blockHash(block)
        if HasWork(block.Hash, chain.ExpectedDifficulty(height)) {
            break
        }
        block.Nonce++
    }

    err := chain.AddBlock(block)
    if err == nil || !strings.Contains(err.Error(), "EVM commitment rejected") {
        t.Fatalf("expected fail-closed EVM rejection, got %v", err)
    }
    afterState, err := json.Marshal(chain)
    if err != nil {
        t.Fatalf("marshal post-state: %v", err)
    }
    if len(chain.Blocks) != beforeHeight || chain.Issued != beforeIssued || !bytes.Equal(beforeState, afterState) {
        t.Fatal("rejected EVM block mutated canonical Bitcoin/UTXO/AMM chain state")
    }
}
""")
print("installed fail-closed AddBlock guard and regression test")
