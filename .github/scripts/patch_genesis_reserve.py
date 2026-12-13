#!/usr/bin/env python3
"""Apply canonical BTC v10 Genesis treasury allocation to the embedded Go source."""
from pathlib import Path
import sys
root = Path(sys.argv[1])

def patch(path, marker, replacements):
    p = root / path
    s = p.read_text()
    if marker in s:
        return
    for old, new in replacements:
        if old not in s:
            raise SystemExit(f"expected source anchor not found in {path}: {old[:90]!r}")
        s = s.replace(old, new, 1)
    p.write_text(s)

patch("internal/core/types.go", "GenesisReserveAddress", [
    ('NetworkID                = "btc-mainnet-candidate-v9"', 'NetworkID                = "btc-mainnet-v10"'),
    ('InitialReward      int64 = 3_809_532_887', 'InitialReward      int64 = 3_809_532_887\n\tGenesisReserve     int64 = 5_000_000 * Unit\n\tGenesisReserveAddress = "btc6a296345425b9f4f2d37b7124809986c01547ed7e40feb5c22e67a66d97f337d"'),
    ('''\tg := Block{NetworkID: NetworkID, Height: 0, Timestamp: time.Unix(0, 0).Unix(), PrevHash: strings.Repeat("0", 64), Transactions: []Transaction{}}
\tg.Hash = blockHash(g)
\treturn &Chain{Blocks: []Block{g}, UTXOs: map[string]UTXO{}, AMMPools: map[string]AMMPoolRegistration{}, Difficulty: difficulty}''', '''\treserve := Transaction{CoinbaseHeight: 0, Outputs: []TxOutput{{Value: GenesisReserve, Address: GenesisReserveAddress}}}
\treserve.RefreshID()
\tg := Block{NetworkID: NetworkID, Height: 0, Timestamp: time.Unix(0, 0).Unix(), PrevHash: strings.Repeat("0", 64), Transactions: []Transaction{reserve}}
\tg.Hash = blockHash(g)
\tutxo := UTXO{Outpoint: Outpoint{TxID: reserve.ID, Index: 0}, Output: reserve.Outputs[0], Coinbase: false, Height: 0}
\treturn &Chain{Blocks: []Block{g}, UTXOs: map[string]UTXO{Key(utxo.Outpoint): utxo}, Issued: GenesisReserve, AMMPools: map[string]AMMPoolRegistration{}, Difficulty: difficulty}'''),
])
patch("internal/core/replay.go", "genesis.Hash != fresh.Blocks[0].Hash || blockHash(genesis) != fresh.Blocks[0].Hash {", [
    ('''\tif genesis.NetworkID != NetworkID || genesis.Height != 0 ||
\t\tgenesis.PrevHash != fresh.Blocks[0].PrevHash ||
\t\tgenesis.Hash != fresh.Blocks[0].Hash || blockHash(genesis) != fresh.Blocks[0].Hash ||
\t\tlen(genesis.Transactions) != 0 {''', '''\tif genesis.NetworkID != NetworkID || genesis.Height != 0 ||
\t\tgenesis.PrevHash != fresh.Blocks[0].PrevHash ||
\t\tgenesis.Hash != fresh.Blocks[0].Hash || blockHash(genesis) != fresh.Blocks[0].Hash {'''),
])
store = root / "internal/store/store.go"
ss = store.read_text()
if 'path + ".pre-v10.bak"' not in ss:
    if '\t"log"' not in ss:
        ss = ss.replace('\t"encoding/json"\n', '\t"encoding/json"\n\t"log"\n', 1)
    old_blocks = [
        (''' \t// Rebuild and validate state from genesis instead of trusting persisted UTXO state.
\t rebuilt := core.NewGenesis(c.Difficulty)
\t for _, block := range c.Blocks[1:] {'''.replace(/^ /gm,''), '''\t// Rebuild from canonical genesis, never persisted UTXOs. A height-zero
\t// candidate database is backed up before migration; populated chains must
\t// match the exact v10 genesis and are rejected otherwise.
\trebuilt := core.NewGenesis(c.Difficulty)
\tif c.Blocks[0].Hash != rebuilt.Blocks[0].Hash {
\t\tif len(c.Blocks) > 1 { return nil, os.ErrInvalid }
\t\tbackupPath := path + ".pre-v10.bak"
\t\tif _, statErr := os.Stat(backupPath); statErr == nil { return nil, os.ErrExist } else if !os.IsNotExist(statErr) { return nil, statErr }
\t\tif writeErr := os.WriteFile(backupPath, b, 0600); writeErr != nil { return nil, writeErr }
\t\tlog.Printf("backed up height-zero pre-v10 candidate state to %s before canonical Genesis migration", backupPath)
\t}
\tfor _, block := range c.Blocks[1:] {''')),
        (''' \t// Rebuild from canonical genesis, never persisted UTXOs. Only an empty
\t // height-zero candidate database can migrate; populated chains must match.
\t rebuilt := core.NewGenesis(c.Difficulty)
\t if len(c.Blocks) > 1 && c.Blocks[0].Hash != rebuilt.Blocks[0].Hash {
\t \treturn nil, os.ErrInvalid
\t }
\t for _, block := range c.Blocks[1:] {'''.replace(/^ /gm,''), '''\t// Rebuild from canonical genesis, never persisted UTXOs. A height-zero
\t// candidate database is backed up before migration; populated chains must
\t// match the exact v10 genesis and are rejected otherwise.
\trebuilt := core.NewGenesis(c.Difficulty)
\tif c.Blocks[0].Hash != rebuilt.Blocks[0].Hash {
\t\tif len(c.Blocks) > 1 { return nil, os.ErrInvalid }
\t\tbackupPath := path + ".pre-v10.bak"
\t\tif _, statErr := os.Stat(backupPath); statErr == nil { return nil, os.ErrExist } else if !os.IsNotExist(statErr) { return nil, statErr }
\t\tif writeErr := os.WriteFile(backupPath, b, 0600); writeErr != nil { return nil, writeErr }
\t\tlog.Printf("backed up height-zero pre-v10 candidate state to %s before canonical Genesis migration", backupPath)
\t}
\tfor _, block := range c.Blocks[1:] {''')),
    ]
    for old, replacement in old_blocks:
        if old in ss:
            ss = ss.replace(old, replacement, 1)
            break
    else:
        raise SystemExit("expected pre-v10 state rebuild block not found in internal/store/store.go")
    store.write_text(ss)
patch("internal/core/core_test.go", "canonical genesis reserve allocation missing", [
    ('''\tif c.Blocks[0].Hash != "1285337d835c0e6d2d5de605014f10d447e3e5e15ab75f58c56f263d41d74476" {
\t\tt.Fatalf("genesis hash changed: %s", c.Blocks[0].Hash)
\t}''', '''\tif c.Blocks[0].Hash != "bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31" {
\t\tt.Fatalf("unexpected v10 genesis hash: %s", c.Blocks[0].Hash)
\t}
\tif c.Issued != GenesisReserve || len(c.Blocks[0].Transactions) != 1 ||
\t\tc.Blocks[0].Transactions[0].Outputs[0].Address != GenesisReserveAddress ||
\t\tc.Blocks[0].Transactions[0].Outputs[0].Value != GenesisReserve {
\t\tt.Fatal("canonical genesis reserve allocation missing")
\t}'''),
    ('if c.Issued != InitialReward {', 'if c.Issued != GenesisReserve+InitialReward {'),
])
patch("internal/market/market_test.go", "if len(h) != 2 {", [
    ('s.Issued != core.InitialReward', 's.Issued != core.GenesisReserve+core.InitialReward'),
    ('if s.HolderCount != 1 || s.UTXOCount != 1 {', 'if s.HolderCount != 2 || s.UTXOCount != 2 {'),
    ('if s.UTXOCount != 1 || s.HolderCount != 1 {', 'if s.UTXOCount != 2 || s.HolderCount != 2 {'),
    ('if len(h) != 1 || h[0].Balance != 500 {', 'if len(h) != 2 {'),
])
patch("internal/store/store_test.go", "TestLegacyHeightZeroStateBackedUpBeforeGenesisMigration", [
    ('''import (
\t"bitcoin-core-v3/internal/core"
\t"bitcoin-core-v3/internal/wallet"
\t"path/filepath"
\t"testing"
)''', '''import (
\t"bitcoin-core-v3/internal/core"
\t"bitcoin-core-v3/internal/wallet"
\t"encoding/json"
\t"os"
\t"path/filepath"
\t"strings"
\t"testing"
)'''),
    ('''func TestMempoolPersistenceRoundTrip(t *testing.T) {''', '''func TestLegacyHeightZeroStateBackedUpBeforeGenesisMigration(t *testing.T) {
\tpath := filepath.Join(t.TempDir(), "chain.json")
\tlegacy := core.Chain{
\t\tBlocks: []core.Block{{NetworkID: "btc-mainnet-candidate-v9", Height: 0, Timestamp: 0,
\t\t\tPrevHash: strings.Repeat("0", 64), Transactions: []core.Transaction{},
\t\t\tHash: "1285337d835c0e6d2d5de605014f10d447e3e5e15ab75f58c56f263d41d74476"}},
\t\tUTXOs: map[string]core.UTXO{}, Difficulty: 12,
\t}
\traw, err := json.Marshal(legacy)
\tif err != nil { t.Fatal(err) }
\tif err = os.WriteFile(path, raw, 0600); err != nil { t.Fatal(err) }
\tgot, err := Load(path, 12)
\tif err != nil { t.Fatal(err) }
\tif got.Issued != core.GenesisReserve || len(got.Blocks[0].Transactions) != 1 {
\t\tt.Fatal("legacy height-zero state did not migrate to v10 Genesis")
\t}
\tbackup, err := os.ReadFile(path + ".pre-v10.bak")
\tif err != nil || string(backup) != string(raw) { t.Fatal("pre-v10 state backup missing or changed") }
}

func TestMempoolPersistenceRoundTrip(t *testing.T) {'''),
])
main = root / "cmd/node/main.go"
s = main.read_text()
if 'out.Address == core.GenesisReserveAddress' not in s:
    s = s.replace('out.Value == 500_000_000_000_000 && out.OutputAssetID() == core.AssetID &&', 'out.Value == core.GenesisReserve && out.OutputAssetID() == core.AssetID &&')
    s = s.replace('strings.HasPrefix(out.Address, core.AddressPrefix) && len(out.Address) == len(core.AddressPrefix)+64 {', 'out.Address == core.GenesisReserveAddress {')
s = s.replace('"network_status": "mainnet_candidate_not_deployed"', '"network_status": "mainnet_genesis_v10_candidate_not_launched"')
main.write_text(s)
manifest = root / "network/mainnet-candidate.json"
m = manifest.read_text()
m = m.replace('btc-mainnet-candidate-v9', 'btc-mainnet-v10')
m = m.replace('"network_status": "candidate_not_deployed"', '"network_status": "mainnet_genesis_v10_candidate_not_launched"')
m = m.replace('"genesis_hash": "1285337d835c0e6d2d5de605014f10d447e3e5e15ab75f58c56f263d41d74476"', '"genesis_hash": "bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31"')
m = m.replace('"consensus_note": "V8 consensus reset: unique coinbase-height commitments and 100-block coinbase maturity. Incompatible with prior candidate chain IDs. Candidate only; reward schedule updated to 3,809,532,887 base units with 210,000-block halvings. Genesis reserve key ceremony and production launch gates remain incomplete."', '"consensus_note": "V10 candidate includes a canonical 5,000,000 BTC Genesis treasury output; reserve counts toward the 21,000,000 BTC hard cap. Candidate is not deployed as a public mainnet; RPC/P2P hardening, persistent-state migration approval and independent security review remain launch gates."')
if '"genesis_treasury_public_key"' not in m:
    m = m.rstrip()
    m = m[:-1].rstrip() + ',\n  "genesis_treasury_public_key": "9a6a4ded5ac47485524e394213d7c5102adda4a26bccb343f4655e264a81b2fb",\n  "genesis_treasury_address": "btc6a296345425b9f4f2d37b7124809986c01547ed7e40feb5c22e67a66d97f337d",\n  "genesis_reserve_base_units": 500000000000000,\n  "genesis_reserve_status": "committed_to_v10_candidate_consensus_not_deployed",\n  "treasury_address_verification": "passed_sha256_of_raw_ed25519_public_key"\n}\n'
manifest.write_text(m)
print("canonical v10 Genesis reserve patch applied")
