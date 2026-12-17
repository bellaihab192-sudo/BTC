package execution

import (
	"errors"
	"testing"

	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
)

func TestOpenPublishedConsensusSnapshotRequiresMatchingProfile(t *testing.T) {
	root := t.TempDir()
	db := state.NewDatabaseForTesting()
	parent, err := state.New(types.EmptyRootHash, db)
	if err != nil { t.Fatal(err) }
	fingerprint := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	tip := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := PublishCommittedConsensusSnapshot(root, "", tip, []byte("btc"), parent.Copy(), db, 7, false, fingerprint); err != nil { t.Fatal(err) }

	manifest, btc, reopened, descriptor, err := OpenPublishedConsensusSnapshot(root, db, fingerprint)
	if err != nil { t.Fatal(err) }
	if manifest.ProfileFingerprint != fingerprint || string(btc) != "btc" || reopened == nil || descriptor.Root.Hex() != manifest.EVMStateRoot {
		t.Fatal("matching consensus snapshot did not reopen consistently")
	}

	_, _, _, _, err = OpenPublishedConsensusSnapshot(root, db, "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc")
	if err == nil { t.Fatal("snapshot from a different consensus profile was accepted") }
}

func TestOpenPublishedConsensusSnapshotRejectsLegacyUnboundSnapshot(t *testing.T) {
	root := t.TempDir()
	tip := "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
	if err := PublishSnapshot(root, "", tip, []byte("btc"), []byte("legacy-evm")); err != nil { t.Fatal(err) }
	db := state.NewDatabaseForTesting()
	fingerprint := "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	_, _, _, _, err := OpenPublishedConsensusSnapshot(root, db, fingerprint)
	if err == nil || errors.Is(err, ErrSnapshotCorrupt) {
		t.Fatalf("legacy unbound snapshot should fail profile gate, got %v", err)
	}
}
