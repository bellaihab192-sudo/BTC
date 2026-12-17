package bridgejournal

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestObserverHTTPClientRestrictsPlainHTTP(t *testing.T) {
	if _, _, err := observerHTTPClient("http://observer.example.com"); err == nil {
		t.Fatal("public plaintext observer URL was accepted")
	}
	if _, _, err := observerHTTPClient("http://btc-mainnet-observer.railway.internal:8080"); err != nil {
		t.Fatalf("Railway private URL rejected: %v", err)
	}
	if _, _, err := observerHTTPClient("https://user:pass@observer.example.com"); err == nil {
		t.Fatal("URL with embedded credentials was accepted")
	}
}

func TestBitcoinObserverEventFinalityAndReorg(t *testing.T) {
	j, err := Open(filepath.Join(t.TempDir(), "journal.json"), "btc-mainnet-v10", "local-genesis")
	if err != nil {
		t.Fatal(err)
	}
	txid := strings.Repeat("a", 64)
	event := Event{
		NetworkID: "btc-mainnet-v10", NetworkGenesis: "local-genesis",
		AssetKey: "bitcoin:mainnet:BTC", TxID: txid, EventIndex: 1,
		BlockID: strings.Repeat("b", 64), Height: 900000, To: "0014abcd",
		AmountBaseUnits: "125000", Decimals: 8, Finality: 2,
		VerificationSource: "bitcoin-mainnet-observer:" + bitcoinGenesis,
		ObservedAt:         time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC),
	}
	stored, created, err := j.AppendObservation(event)
	if err != nil || !created {
		t.Fatalf("append: created=%v err=%v", created, err)
	}
	if err := j.updateFinality(stored.EventID, 12); err != nil {
		t.Fatal(err)
	}
	found, ok := j.findBitcoinEvent(txid, 1)
	if !ok || found.Finality != 12 {
		t.Fatalf("observer event not found with updated finality: %+v", found)
	}
	if _, err := j.Transition(found.EventID, "reorged", 0); err != nil {
		t.Fatal(err)
	}
	events, err := j.Events()
	if err != nil || len(events) != 1 || events[0].State != "reorged" {
		t.Fatalf("reorg not persisted: events=%+v err=%v", events, err)
	}
}
