package main

import (
	"bufio"
	"os"
	"path/filepath"
	"testing"
)

func testObservation(txid, state string, confirmations int64) bridgeObservation {
	return bridgeObservation{
		TxID: txid, Vout: 1, State: state, BlockHash: "block-a",
		BlockHeight: 100, Confirmations: confirmations,
		AmountSatoshis: 250000, ScriptPubKey: "0014abcd",
		ProofVerified: state != "reorged",
	}
}

func countJournalLines(t *testing.T, path string) int {
	t.Helper()
	f, err := os.Open(path)
	if err != nil { t.Fatal(err) }
	defer f.Close()
	s := bufio.NewScanner(f)
	n := 0
	for s.Scan() { n++ }
	if err := s.Err(); err != nil { t.Fatal(err) }
	return n
}

func TestJournalReplaysLatestStateAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	j, err := openEventJournal(path)
	if err != nil { t.Fatal(err) }
	if err := j.record(testObservation("tx-a", "confirming", 2)); err != nil { t.Fatal(err) }
	if err := j.record(testObservation("tx-a", "confirmed_observation", 6)); err != nil { t.Fatal(err) }
	if err := j.close(); err != nil { t.Fatal(err) }

	restarted, err := openEventJournal(path)
	if err != nil { t.Fatal(err) }
	defer restarted.close()
	got, ok := restarted.lookup("tx-a", 1)
	if !ok { t.Fatal("expected replayed observation") }
	if got.State != "confirmed_observation" || got.Confirmations != 6 {
		t.Fatalf("unexpected replayed state: %+v", got)
	}
	if len(restarted.snapshot()) != 1 { t.Fatalf("expected one latest observation, got %d", len(restarted.snapshot())) }
}

func TestJournalDeduplicatesUnchangedObservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	j, err := openEventJournal(path)
	if err != nil { t.Fatal(err) }
	defer j.close()
	ev := testObservation("tx-b", "confirming", 3)
	if err := j.record(ev); err != nil { t.Fatal(err) }
	if err := j.record(ev); err != nil { t.Fatal(err) }
	if got := countJournalLines(t, path); got != 1 {
		t.Fatalf("expected duplicate to be omitted; got %d lines", got)
	}
}

func TestJournalPersistsConfirmationChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	j, err := openEventJournal(path)
	if err != nil { t.Fatal(err) }
	defer j.close()
	if err := j.record(testObservation("tx-c", "confirming", 2)); err != nil { t.Fatal(err) }
	if err := j.record(testObservation("tx-c", "confirming", 3)); err != nil { t.Fatal(err) }
	if got := countJournalLines(t, path); got != 2 {
		t.Fatalf("expected confirmation transition to persist; got %d lines", got)
	}
	ev, ok := j.lookup("tx-c", 1)
	if !ok || ev.Confirmations != 3 { t.Fatalf("latest confirmation not retained: %+v, %v", ev, ok) }
}

func TestJournalFailsClosedOnCorruptRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	if err := os.WriteFile(path, []byte("{not-json}\n"), 0600); err != nil { t.Fatal(err) }
	j, err := openEventJournal(path)
	if err == nil {
		j.close()
		t.Fatal("expected corrupt journal to prevent startup")
	}
}

func TestJournalRetainsReorgAsLatestState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	j, err := openEventJournal(path)
	if err != nil { t.Fatal(err) }
	if err := j.record(testObservation("tx-d", "confirmed_observation", 8)); err != nil { t.Fatal(err) }
	reorg := testObservation("tx-d", "reorged", 0)
	reorg.BlockHash = ""
	if err := j.record(reorg); err != nil { t.Fatal(err) }
	if err := j.close(); err != nil { t.Fatal(err) }

	restarted, err := openEventJournal(path)
	if err != nil { t.Fatal(err) }
	defer restarted.close()
	ev, ok := restarted.lookup("tx-d", 1)
	if !ok || ev.State != "reorged" || ev.ProofVerified {
		t.Fatalf("reorg state not retained: %+v, %v", ev, ok)
	}
}
