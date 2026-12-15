package store

import (
	"bitcoin-core-v3/internal/core"
	"bitcoin-core-v3/internal/wallet"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestPersistenceRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "chain.json")
	c := core.NewGenesis(8)
	if _, e := c.Mine("btcminer", nil); e != nil {
		t.Fatal(e)
	}
	if e := Save(p, c); e != nil {
		t.Fatal(e)
	}
	got, e := Load(p, 8)
	if e != nil {
		t.Fatal(e)
	}
	if len(got.Blocks) != 2 || got.Issued != c.Issued {
		t.Fatal("roundtrip mismatch")
	}
}

func TestLiquidityReserveIsRebuiltFromBlocksOnReload(t *testing.T) {
	w, err := wallet.New()
	if err != nil {
		t.Fatal(err)
	}
	c := core.NewGenesis(1)
	for i := uint64(0); i < core.CoinbaseMaturity; i++ {
		timestamp := int64(i+1) * core.TargetBlockSeconds
		if _, err = c.MineAt(w.Address, nil, timestamp); err != nil {
			t.Fatal(err)
		}
	}
	coins := c.FindUTXOs(w.Address)
	var spendable core.UTXO
	found := false
	for _, coin := range coins {
		if coin.Coinbase && coin.Height == 1 {
			spendable = coin
			found = true
			break
		}
	}
	if !found {
		t.Fatal("mature miner reward missing")
	}
	reserve := spendable.Output.Value - 100
	tx := core.Transaction{
		Inputs:          []core.TxInput{{Previous: spendable.Outpoint}},
		Outputs:         []core.TxOutput{{Value: reserve, Address: w.Address, PoolID: "btc-native"}, {Value: 100, Address: w.Address}},
		LiquidityAction: "add", PoolID: "btc-native",
	}
	if err = core.SignInput(&tx, 0, w.Private()); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Mine(w.Address, []core.Transaction{tx}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "chain.json")
	if err = Save(p, c); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.LiquidityReserves()["btc-native"] != reserve {
		t.Fatalf("reserve replay mismatch: %+v", got.LiquidityReserves())
	}
}

func TestLegacyHeightZeroStateBackedUpBeforeGenesisMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chain.json")
	legacy := core.Chain{
		Blocks: []core.Block{{NetworkID: "btc-mainnet-candidate-v9", Height: 0, Timestamp: 0,
			PrevHash: strings.Repeat("0", 64), Transactions: []core.Transaction{},
			Hash: "1285337d835c0e6d2d5de605014f10d447e3e5e15ab75f58c56f263d41d74476"}},
		UTXOs: map[string]core.UTXO{}, Difficulty: 12,
	}
	raw, err := json.Marshal(legacy)
	if err != nil { t.Fatal(err) }
	if err = os.WriteFile(path, raw, 0600); err != nil { t.Fatal(err) }
	got, err := Load(path, 12)
	if err != nil { t.Fatal(err) }
	if got.Issued != core.GenesisReserve || len(got.Blocks[0].Transactions) != 1 {
		t.Fatal("legacy height-zero state did not migrate to v10 Genesis")
	}
	backup, err := os.ReadFile(path + ".pre-v10.bak")
	if err != nil || string(backup) != string(raw) { t.Fatal("pre-v10 state backup missing or changed") }
}

func TestMempoolPersistenceRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node", "mempool.json")
	want := []core.Transaction{{ID: "tx-one", Inputs: []core.TxInput{{Previous: core.Outpoint{TxID: "abc", Index: 2}}}}}
	if err := SaveMempool(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadMempool(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != want[0].ID || got[0].Inputs[0].Previous != want[0].Inputs[0].Previous {
		t.Fatalf("round trip mismatch: %#v", got)
	}
}

func TestLoadMissingMempoolIsEmpty(t *testing.T) {
	got, err := LoadMempool(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, err %v", got, err)
	}
}


func TestWriteAtomicFileConcurrentSavesLeaveCompletePayload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chain.json")
	payloads := [][]byte{
		[]byte("canonical-state-A"),
		[]byte("canonical-state-B"),
		[]byte("canonical-state-C"),
		[]byte("canonical-state-D"),
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(payloads))
	for _, payload := range payloads {
		payload := payload
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- writeAtomicFile(path, payload, 0600)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	valid := false
	for _, payload := range payloads {
		if string(got) == string(payload) {
			valid = true
			break
		}
	}
	if !valid {
		t.Fatalf("final file contains a partial or unknown payload: %q", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "chain.json" {
		t.Fatalf("temporary files were left behind: %+v", entries)
	}
}

func TestWriteAtomicFileReplacesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomicFile(path, []byte("new-complete-state"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new-complete-state" {
		t.Fatalf("unexpected replacement payload: %q", got)
	}
}
