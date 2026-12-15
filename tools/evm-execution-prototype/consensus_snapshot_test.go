package execution

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/holiman/uint256"
)

func TestConsensusSnapshotBindsTrieRootAndProfileFingerprint(t *testing.T) {
	root := t.TempDir()
	db := state.NewDatabaseForTesting()
	parent, err := state.New(types.EmptyRootHash, db)
	if err != nil { t.Fatal(err) }
	candidate := parent.Copy()
	candidate.SetBalance(common.HexToAddress("0x00000000000000000000000000000000000000f1"), uint256.NewInt(1234), tracing.BalanceChangeUnspecified)
	tip := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	fingerprint := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := PublishCommittedConsensusSnapshot(root, "", tip, []byte("btc-state"), candidate, db, 42, false, fingerprint); err != nil {
		t.Fatal(err)
	}
	manifest, btc, descriptorBytes, err := ReadPublishedSnapshot(root)
	if err != nil { t.Fatal(err) }
	if manifest.Version != 2 || manifest.ProfileFingerprint != fingerprint || string(btc) != "btc-state" {
		t.Fatalf("profile-bound manifest mismatch: %+v", manifest)
	}
	var descriptor StateSnapshotDescriptor
	if err := json.Unmarshal(descriptorBytes, &descriptor); err != nil { t.Fatal(err) }
	if manifest.EVMStateRoot != descriptor.Root.Hex() {
		t.Fatalf("manifest root %s does not match trie descriptor %s", manifest.EVMStateRoot, descriptor.Root.Hex())
	}
}

func TestConsensusSnapshotRejectsInvalidProfileFingerprintWithoutPublishing(t *testing.T) {
	root := t.TempDir()
	db := state.NewDatabaseForTesting()
	parent, err := state.New(types.EmptyRootHash, db)
	if err != nil { t.Fatal(err) }
	if err := PublishCommittedConsensusSnapshot(root, "", "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc", []byte("btc"), parent.Copy(), db, 1, false, "not-a-sha256"); err == nil {
		t.Fatal("invalid profile fingerprint accepted")
	}
	if _, _, _, err := ReadPublishedSnapshot(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid profile created a canonical snapshot: %v", err)
	}
}

func TestConsensusSnapshotReaderRejectsManifestRootTampering(t *testing.T) {
	root := t.TempDir()
	db := state.NewDatabaseForTesting()
	parent, err := state.New(types.EmptyRootHash, db)
	if err != nil { t.Fatal(err) }
	tip := "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
	fingerprint := "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	if err := PublishCommittedConsensusSnapshot(root, "", tip, []byte("btc"), parent.Copy(), db, 2, false, fingerprint); err != nil { t.Fatal(err) }
	manifestPath := filepath.Join(root, "generation-"+tip, "manifest.json")
	data, err := os.ReadFile(manifestPath); if err != nil { t.Fatal(err) }
	var manifest SnapshotManifest
	if err := json.Unmarshal(data, &manifest); err != nil { t.Fatal(err) }
	manifest.EVMStateRoot = "0x" + "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	data, err = json.Marshal(manifest); if err != nil { t.Fatal(err) }
	if err := os.WriteFile(manifestPath, data, 0600); err != nil { t.Fatal(err) }
	if _, _, _, err := ReadPublishedSnapshot(root); !errors.Is(err, ErrSnapshotCorrupt) {
		t.Fatalf("tampered root accepted: %v", err)
	}
}

func TestConsensusSnapshotRecoveryRejectsManifestRootTampering(t *testing.T) {
	root := t.TempDir()
	db := state.NewDatabaseForTesting()
	parent, err := state.New(types.EmptyRootHash, db)
	if err != nil { t.Fatal(err) }
	tip := "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	fingerprint := "1111111111111111111111111111111111111111111111111111111111111111"
	if err := PublishCommittedConsensusSnapshot(root, "", tip, []byte("btc"), parent.Copy(), db, 3, false, fingerprint); err != nil { t.Fatal(err) }
	manifestPath := filepath.Join(root, "generation-"+tip, "manifest.json")
	data, err := os.ReadFile(manifestPath); if err != nil { t.Fatal(err) }
	var manifest SnapshotManifest
	if err := json.Unmarshal(data, &manifest); err != nil { t.Fatal(err) }
	manifest.EVMStateRoot = "0x" + "2222222222222222222222222222222222222222222222222222222222222222"
	data, err = json.Marshal(manifest); if err != nil { t.Fatal(err) }
	if err := os.WriteFile(manifestPath, data, 0600); err != nil { t.Fatal(err) }

	// Simulate a crash after the immutable generation directory was renamed
	// but before CURRENT was published. Recovery must validate the orphan
	// against the still-current parent (the empty tip), not the new generation.
	if err := os.Remove(filepath.Join(root, "CURRENT")); err != nil { t.Fatal(err) }

	if err := RecoverSnapshotPublication(root, "", tip); !errors.Is(err, ErrSnapshotCorrupt) {
		t.Fatalf("tampered recovery root accepted: %v", err)
	}
	if _, _, _, err := ReadPublishedSnapshot(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("tampered recovery generation became canonical: %v", err)
	}
}
