package execution

import (
	"errors"
	"strings"
	"testing"
)

func TestPreparePairDurableDoesNotPublishBeforeHEAD(t *testing.T) {
	journal, parent, btc, evm, root, profile := atomicJournalFixture(t)
	if err := journal.CommitPair("", parent, btc, evm, root, profile); err != nil {
		t.Fatal(err)
	}
	next := strings.Repeat("8", 64)
	if err := journal.PreparePairDurable(parent, "", next, []byte("btc-prepared"), evm, root, profile); err != nil {
		t.Fatal(err)
	}
	record, gotBTC, _, err := journal.ReadCanonical()
	if err != nil {
		t.Fatal(err)
	}
	if record.NewTip != parent || string(gotBTC) != string(btc) {
		t.Fatal("preparation changed canonical HEAD before explicit publication")
	}
	if err := journal.PublishHEADDurable(parent, next); err != nil {
		t.Fatal(err)
	}
	record, gotBTC, _, err = journal.ReadCanonical()
	if err != nil {
		t.Fatal(err)
	}
	if record.NewTip != next || string(gotBTC) != "btc-prepared" {
		t.Fatal("HEAD did not select the prepared paired generation")
	}
}

func TestPublishHEADDurableRejectsStaleParent(t *testing.T) {
	journal, parent, btc, evm, root, profile := atomicJournalFixture(t)
	if err := journal.CommitPair("", parent, btc, evm, root, profile); err != nil {
		t.Fatal(err)
	}
	next := strings.Repeat("8", 64)
	if err := journal.PreparePairDurable(parent, "", next, []byte("btc-prepared"), evm, root, profile); err != nil {
		t.Fatal(err)
	}
	if err := journal.PublishHEADDurable(strings.Repeat("9", 64), next); !errors.Is(err, ErrAtomicParentMismatch) {
		t.Fatalf("stale publication error = %v", err)
	}
	record, gotBTC, _, err := journal.ReadCanonical()
	if err != nil {
		t.Fatal(err)
	}
	if record.NewTip != parent || string(gotBTC) != string(btc) {
		t.Fatal("stale HEAD publication changed canonical generation")
	}
}

func TestPublishHEADDurableRejectsUnpreparedGeneration(t *testing.T) {
	journal, parent, btc, evm, root, profile := atomicJournalFixture(t)
	if err := journal.CommitPair("", parent, btc, evm, root, profile); err != nil {
		t.Fatal(err)
	}
	if err := journal.PublishHEADDurable(parent, strings.Repeat("8", 64)); err == nil {
		t.Fatal("unprepared generation was published")
	}
	record, gotBTC, _, err := journal.ReadCanonical()
	if err != nil {
		t.Fatal(err)
	}
	if record.NewTip != parent || string(gotBTC) != string(btc) {
		t.Fatal("failed publication changed canonical generation")
	}
}
