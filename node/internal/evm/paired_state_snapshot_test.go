package execution

import (
	"errors"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/holiman/uint256"
)

func TestPublishedBundleReopensExactCommittedGethState(t *testing.T) {
	root := t.TempDir()
	database := state.NewDatabaseForTesting()
	parent, err := state.New(types.EmptyRootHash, database)
	if err != nil { t.Fatal(err) }
	candidate := parent.Copy()
	account := common.HexToAddress("0x00000000000000000000000000000000000000e5")
	candidate.SetBalance(account, uint256.NewInt(9001002), tracing.BalanceChangeUnspecified)

	tip := "abababababababababababababababababababababababababababababababab"
	btcPayload := []byte("validated bitcoin block-store snapshot")
	if err := PublishCommittedStateSnapshot(root, "", tip, btcPayload, candidate, database, 900, false); err != nil {
		t.Fatalf("publish paired BTC/Geth snapshot: %v", err)
	}
	manifest, gotBTC, reopened, descriptor, err := OpenPublishedStateSnapshot(root, database)
	if err != nil { t.Fatalf("open paired snapshot: %v", err) }
	if manifest.NewTip != tip || string(gotBTC) != string(btcPayload) { t.Fatal("paired BTC snapshot metadata mismatch") }
	if descriptor.BlockNumber != 900 { t.Fatalf("descriptor block number = %d", descriptor.BlockNumber) }
	if got := reopened.GetBalance(account); got.Cmp(uint256.NewInt(9001002)) != 0 { t.Fatalf("restored balance = %s", got) }
	if got := reopened.IntermediateRoot(false); got != descriptor.Root { t.Fatal("reopened trie root differs from published descriptor") }
	if got := parent.GetBalance(account); !got.IsZero() { t.Fatal("publishing candidate mutated parent state") }
}

func TestFailedPairedSnapshotPublicationDoesNotMoveCurrent(t *testing.T) {
	root := t.TempDir()
	database := state.NewDatabaseForTesting()
	parent, err := state.New(types.EmptyRootHash, database)
	if err != nil { t.Fatal(err) }
	candidate := parent.Copy()
	candidate.SetBalance(common.HexToAddress("0x00000000000000000000000000000000000000e6"), uint256.NewInt(1), tracing.BalanceChangeUnspecified)

	tipA := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	tipB := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := PublishSnapshot(root, "", tipA, []byte("btc-a"), []byte("evm-a")); err != nil { t.Fatal(err) }
	err = PublishCommittedStateSnapshot(root, tipB, "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc", []byte("btc-c"), candidate, database, 901, false)
	if !errors.Is(err, ErrSnapshotParentMismatch) { t.Fatalf("expected parent mismatch, got %v", err) }
	manifest, _, _, err := ReadPublishedSnapshot(root)
	if err != nil { t.Fatal(err) }
	if manifest.NewTip != tipA { t.Fatal("failed paired publication changed CURRENT") }
}
