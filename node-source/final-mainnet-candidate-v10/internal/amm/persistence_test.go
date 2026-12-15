package amm

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestEngineSnapshotRoundTripAndDeterministicOrdering(t *testing.T) {
	e := NewEngine()
	if _, err := e.AddLiquidity("z-pool", "asset:z", "asset:y", "zoe", 900, 1800, 30, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.AddLiquidity("a-pool", "btc:native", "token:usd", "alice", 1000, 2000, 25, 1); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "state", "amm.json")
	if err := e.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadEngine(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.Pools(); len(got) != 2 || got[0].ID != "a-pool" || got[1].ID != "z-pool" {
		t.Fatalf("unexpected pool order: %+v", got)
	}
	for _, id := range []string{"a-pool", "z-pool"} {
		before, _ := e.Snapshot(id)
		after, _ := loaded.Snapshot(id)
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("pool %s changed on round trip", id)
		}
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Save(path); err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("identical engine state did not serialize deterministically")
	}
}

func TestEngineSnapshotRejectsTampering(t *testing.T) {
	e := NewEngine()
	if _, err := e.AddLiquidity("p", "a:one", "b:two", "alice", 1000, 2000, 30, 1); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "amm.json")
	if err := e.Save(path); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(b), `"reserve0_base_units": 1000`, `"reserve0_base_units": 1001`, 1)
	if changed == string(b) {
		t.Fatal("test fixture did not find reserve field")
	}
	if err := os.WriteFile(path, []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadEngine(path); err == nil {
		t.Fatal("tampered snapshot accepted")
	}
}

func TestEngineSnapshotRejectsInvalidLPAccounting(t *testing.T) {
	e := NewEngine()
	if _, err := e.AddLiquidity("p", "a:one", "b:two", "alice", 1000, 2000, 30, 1); err != nil {
		t.Fatal(err)
	}
	e.mu.Lock()
	e.pools["p"].LPBalances["mallory"] = 1
	e.mu.Unlock()
	if err := e.Save(filepath.Join(t.TempDir(), "bad.json")); err == nil {
		t.Fatal("invalid LP accounting was saved")
	}
}
