package execution

import (
	"strings"
	"testing"
)

func TestReadGenerationVerifiesImmutablePairedPayload(t *testing.T) {
	journal, parent, btc, evm, root, profile := atomicJournalFixture(t)
	if err := journal.CommitPair("", parent, btc, evm, root, profile); err != nil { t.Fatal(err) }
	next := strings.Repeat("8", 64)
	if err := journal.CommitPair(parent, next, []byte("btc-next"), evm, root, profile); err != nil { t.Fatal(err) }

	record, gotBTC, gotEVM, err := journal.ReadGeneration(parent)
	if err != nil { t.Fatal(err) }
	if record.NewTip != parent || string(gotBTC) != string(btc) || string(gotEVM) != string(evm) {
		t.Fatal("generation reader returned mismatched paired payload")
	}
	ancestor, err := journal.IsAncestor(parent, next)
	if err != nil { t.Fatal(err) }
	if !ancestor { t.Fatal("committed parent was not recognized as ancestor") }
	ancestor, err = journal.IsAncestor(strings.Repeat("9", 64), next)
	if err != nil { t.Fatal(err) }
	if ancestor { t.Fatal("unrelated generation was accepted as ancestor") }
}
