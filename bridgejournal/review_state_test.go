package bridgejournal

import (
	"path/filepath"
	"testing"
)

func TestManualReviewMustReturnToConfirmingBeforeFinalization(t *testing.T) {
	j, err := Open(filepath.Join(t.TempDir(), "journal.json"), "btc-mainnet-v10", "genesis-abc")
	if err != nil { t.Fatal(err) }
	e, _, err := j.AppendObservation(sample())
	if err != nil { t.Fatal(err) }
	if _, err = j.Transition(e.EventID, "manual_review", 0); err != nil { t.Fatal(err) }
	if _, err = j.Transition(e.EventID, "finalized", 12); err == nil {
		t.Fatal("manual-review event finalized without returning to confirming")
	}
	if _, err = j.Transition(e.EventID, "confirming", 12); err != nil { t.Fatal(err) }
	finalized, err := j.Transition(e.EventID, "finalized", 12)
	if err != nil { t.Fatal(err) }
	if finalized.State != "finalized" || finalized.Finality != 12 { t.Fatalf("unexpected finalized event: %+v", finalized) }
}
