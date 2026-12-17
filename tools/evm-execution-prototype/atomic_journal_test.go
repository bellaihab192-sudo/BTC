package execution

import (
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func atomicJournalFixture(t *testing.T) (*AtomicJournal, string, []byte, []byte, string, string) {
	t.Helper()
	root := t.TempDir()
	journal, err := NewAtomicJournal(root)
	if err != nil { t.Fatal(err) }
	tip := strings.Repeat("1", 64)
	evmRoot := common.HexToHash("0x"+strings.Repeat("2", 64))
	profile := strings.Repeat("3", 64)
	descriptor, err := json.Marshal(StateSnapshotDescriptor{Version: 1, BlockNumber: 7, Root: evmRoot})
	if err != nil { t.Fatal(err) }
	return journal, tip, []byte("btc-candidate-seven"), descriptor, evmRoot.Hex(), profile
}

func TestAtomicJournalPublishesBTCAndEVMFromOneHEAD(t *testing.T) {
	journal, parent, btc, evm, root, profile := atomicJournalFixture(t)
	next := strings.Repeat("4", 64)
	if err := journal.CommitPair("", parent, btc, evm, root, profile); err != nil { t.Fatal(err) }
	if err := journal.CommitPair(parent, next, []byte("btc-eight"), evm, root, profile); err != nil { t.Fatal(err) }
	record, gotBTC, gotEVM, err := journal.ReadCanonical()
	if err != nil { t.Fatal(err) }
	if record.NewTip != next || string(gotBTC) != "btc-eight" || string(gotEVM) != string(evm) {
		t.Fatal("HEAD did not select one complete paired generation")
	}
}

func TestAtomicJournalRejectsStaleParentWithoutPublishing(t *testing.T) {
	journal, parent, btc, evm, root, profile := atomicJournalFixture(t)
	next := strings.Repeat("4", 64)
	if err := journal.CommitPair("", parent, btc, evm, root, profile); err != nil { t.Fatal(err) }
	if err := journal.CommitPair(strings.Repeat("9", 64), next, []byte("wrong"), evm, root, profile); !errors.Is(err, ErrAtomicParentMismatch) {
		t.Fatalf("stale parent error = %v", err)
	}
	record, gotBTC, _, err := journal.ReadCanonical()
	if err != nil { t.Fatal(err) }
	if record.NewTip != parent || string(gotBTC) != string(btc) { t.Fatal("stale writer changed canonical state") }
}

func TestAtomicJournalCrashBoundariesRecoverOldOrNewPairOnly(t *testing.T) {
	points := []string{"bitcoin_fsync", "evm_fsync", "record_fsync", "stage_dir_fsync", "generation_rename_fsync", "head_temp_fsync", "head_rename"}
	for _, point := range points {
		t.Run(point, func(t *testing.T) {
			journal, parent, btc, evm, root, profile := atomicJournalFixture(t)
			if err := journal.CommitPair("", parent, btc, evm, root, profile); err != nil { t.Fatal(err) }
			next := strings.Repeat("4", 64)
			journal.failpoint = func(at string) error { if at == point { return errors.New("injected crash") }; return nil }
			err := journal.CommitPair(parent, next, []byte("btc-next"), evm, root, profile)
			if err == nil { t.Fatal("expected injected failure") }
			reopened, openErr := NewAtomicJournal(journal.root)
			if openErr != nil { t.Fatal(openErr) }
			record, gotBTC, gotEVM, readErr := reopened.Recover()
			if readErr != nil { t.Fatalf("recovery: %v", readErr) }
			oldPair := record.NewTip == parent && string(gotBTC) == string(btc)
			newPair := record.NewTip == next && string(gotBTC) == "btc-next"
			if !oldPair && !newPair { t.Fatalf("mixed/unknown state after %s", point) }
			if string(gotEVM) != string(evm) { t.Fatalf("EVM payload mismatch after %s", point) }
		})
	}
}

func TestAtomicJournalIgnoresOrphanGenerationAndRejectsCorruptPayload(t *testing.T) {
	journal, parent, btc, evm, root, profile := atomicJournalFixture(t)
	if err := journal.CommitPair("", parent, btc, evm, root, profile); err != nil { t.Fatal(err) }
	orphan := strings.Repeat("5", 64)
	if err := os.Mkdir(filepath.Join(journal.root, "generation-"+orphan), 0700); err != nil { t.Fatal(err) }
	record, _, _, err := journal.ReadCanonical()
	if err != nil || record.NewTip != parent { t.Fatalf("orphan influenced canonical read: %v", err) }
	if err := os.WriteFile(filepath.Join(journal.root, "generation-"+parent, "bitcoin.snapshot"), []byte("tampered"), 0600); err != nil { t.Fatal(err) }
	if _, _, _, err := journal.ReadCanonical(); !errors.Is(err, ErrAtomicJournalCorrupt) {
		t.Fatalf("tampered BTC payload error = %v", err)
	}
}

func TestAtomicJournalReorgRequiresHeavierBranchAndVerifiedForkAncestor(t *testing.T) {
	journal, genesisTip, _, evm, root, profile := atomicJournalFixture(t)
	if err := journal.CommitPair("", genesisTip, []byte("btc-genesis"), evm, root, profile); err != nil { t.Fatal(err) }
	currentTip := strings.Repeat("5", 64)
	if err := journal.CommitPair(genesisTip, currentTip, []byte("old-canonical-btc"), evm, root, profile); err != nil { t.Fatal(err) }
	next := strings.Repeat("6", 64)
	unrelatedFork := strings.Repeat("7", 64)
	if err := journal.CommitReorgPair(currentTip, unrelatedFork, next, big.NewInt(100), big.NewInt(101), []byte("bad-fork"), evm, root, profile); err == nil {
		t.Fatal("unrelated fork point was accepted")
	}
	if err := journal.CommitReorgPair(currentTip, genesisTip, next, big.NewInt(100), big.NewInt(99), []byte("non-heavier"), evm, root, profile); err == nil {
		t.Fatal("non-heavier branch was accepted")
	}
	if err := journal.CommitReorgPair(currentTip, genesisTip, next, big.NewInt(100), big.NewInt(101), []byte("replayed-btc"), evm, root, profile); err != nil { t.Fatal(err) }
	record, btc, _, err := journal.ReadCanonical()
	if err != nil { t.Fatal(err) }
	if record.NewTip != next || record.ParentTip != currentTip || record.ForkPoint != genesisTip || string(btc) != "replayed-btc" {
		t.Fatal("reorg journal record does not bind current tip, verified ancestor, and replayed BTC state")
	}
}
