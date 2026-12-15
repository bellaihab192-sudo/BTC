#!/usr/bin/env python3
"""Apply the reviewed, non-activating EVM block commitment schema to a materialized V10 source tree."""
from pathlib import Path
import sys

root = Path(sys.argv[1])
types_path = root / "internal/core/types.go"
tests_path = root / "internal/core/core_test.go"

types = types_path.read_text()
needle = "type Block struct {\n"
if "type EVMBlockCommitment struct {" not in types:
    if types.count(needle) != 1:
        raise SystemExit("expected exactly one Block struct declaration")
    replacement = """type EVMBlockCommitment struct {
\tVersion          uint32   \`json:"version"\`
\tTransactions     [][]byte \`json:"transactions,omitempty"\`
\tStateRoot        string   \`json:"state_root"\`
\tTransactionsRoot string   \`json:"transactions_root"\`
\tReceiptsRoot     string   \`json:"receipts_root"\`
\tLogsBloom        string   \`json:"logs_bloom"\`
\tGasUsed          uint64   \`json:"gas_used"\`
}

type Block struct {
\tEVM          *EVMBlockCommitment \`json:"evm,omitempty"\`
"""
    types = types.replace(needle, replacement, 1)
    types_path.write_text(types)
else:
    start = types.index("type EVMBlockCommitment struct {")
    end = types.index("\n}", start)
    block = types[start:end]
    if 'Transactions     [][]byte \`json:"transactions,omitempty"\`' not in block:
        block = block.replace(
            '\tVersion          uint32 \`json:"version"\`',
            '\tVersion          uint32   \`json:"version"\`\n\tTransactions     [][]byte \`json:"transactions,omitempty"\`',
            1,
        )
        types = types[:start] + block + types[end:]
        types_path.write_text(types)

tests = tests_path.read_text()
if "TestOptionalEVMCommitmentPreservesLegacyBlockHash" not in tests:
    imports = [
        ('\t"crypto/rand"\n', '\t"bytes"\n\t"crypto/rand"\n'),
        ('\t"crypto/rand"\n', '\t"crypto/rand"\n\t"encoding/json"\n'),
        ('\t"testing"\n', '\t"strings"\n\t"testing"\n'),
    ]
    for old, new in imports:
        if new.splitlines()[0] not in tests:
            if old not in tests:
                raise SystemExit("test import insertion anchor not found")
            tests = tests.replace(old, new, 1)

    anchor = "func TestWalletHistoryShowsConfirmedAndPending(t *testing.T) {"
    if tests.count(anchor) != 1:
        raise SystemExit("expected exactly one wallet-history test insertion anchor")
    addition = """func TestOptionalEVMCommitmentPreservesLegacyBlockHash(t *testing.T) {
\tchain := NewGenesis(12)
\tgenesis := chain.Blocks[0]
\tif genesis.Hash != "bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31" {
\t\tt.Fatalf("legacy genesis hash changed: %s", genesis.Hash)
\t}
\tencoded, err := json.Marshal(genesis)
\tif err != nil {
\t\tt.Fatal(err)
\t}
\tif strings.Contains(string(encoded), "\\\"evm\\\"") {
\t\tt.Fatal("nil EVM commitment must be omitted from legacy block encoding")
\t}
\tif got := blockHash(genesis); got != genesis.Hash {
\t\tt.Fatalf("legacy block hash changed with nil EVM commitment: %s", got)
\t}
}

func TestEVMCommitmentIsIncludedInBlockHash(t *testing.T) {
\tchain := NewGenesis(12)
\tblock := chain.Blocks[0]
\tlegacyHash := blockHash(block)
\tblock.EVM = &EVMBlockCommitment{
\t\tVersion: 1, Transactions: [][]byte{{0x02, 0xc0}},
\t\tStateRoot: "state-root", TransactionsRoot: "tx-root",
\t\tReceiptsRoot: "receipt-root", LogsBloom: "bloom", GasUsed: 21000,
\t}
\tencoded, err := json.Marshal(block)
\tif err != nil {
\t\tt.Fatal(err)
\t}
\tif !strings.Contains(string(encoded), "\\\"evm\\\"") {
\t\tt.Fatal("non-nil EVM commitment missing from block encoding")
\t}
\tif got := blockHash(block); got == legacyHash {
\t\tt.Fatal("EVM commitment must affect the block hash")
\t}
}

func TestEVMCommitmentCarriesOrderedSignedTransactionPayloads(t *testing.T) {
\tchain := NewGenesis(12)
\tblock := chain.Blocks[0]
\tblock.EVM = &EVMBlockCommitment{
\t\tVersion: 1,
\t\tTransactions: [][]byte{{0x02, 0xc0}, {0x02, 0xc1}},
\t\tStateRoot: "state-root",
\t}
\tencoded, err := json.Marshal(block)
\tif err != nil {
\t\tt.Fatal(err)
\t}
\tvar decoded Block
\tif err := json.Unmarshal(encoded, &decoded); err != nil {
\t\tt.Fatal(err)
\t}
\tif decoded.EVM == nil || len(decoded.EVM.Transactions) != 2 ||
\t\t!bytes.Equal(decoded.EVM.Transactions[0], []byte{0x02, 0xc0}) ||
\t\t!bytes.Equal(decoded.EVM.Transactions[1], []byte{0x02, 0xc1}) {
\t\tt.Fatal("ordered EVM transaction payloads did not round-trip")
\t}
}

"""
    tests = tests.replace(anchor, addition + anchor, 1)
    tests_path.write_text(tests)
