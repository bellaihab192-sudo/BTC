package execution

import (
	"errors"

	"github.com/ethereum/go-ethereum/core/state"
)

// OpenPublishedConsensusSnapshot is the startup gate for a production node.
// It refuses legacy/unbound snapshots and any generation created under a
// different immutable consensus profile before reopening the trie.
func OpenPublishedConsensusSnapshot(
	root string,
	database state.Database,
	expectedProfileFingerprint string,
) (SnapshotManifest, []byte, *state.StateDB, StateSnapshotDescriptor, error) {
	if !validSnapshotDigest(expectedProfileFingerprint) {
		return SnapshotManifest{}, nil, nil, StateSnapshotDescriptor{}, errors.New("invalid expected EVM consensus profile fingerprint")
	}
	manifest, bitcoinSnapshot, descriptorBytes, err := ReadPublishedSnapshot(root)
	if err != nil {
		return SnapshotManifest{}, nil, nil, StateSnapshotDescriptor{}, err
	}
	if manifest.Version != 2 || manifest.ProfileFingerprint != expectedProfileFingerprint {
		return SnapshotManifest{}, nil, nil, StateSnapshotDescriptor{}, errors.New("published EVM snapshot consensus profile mismatch")
	}
	reopened, descriptor, err := OpenStateSnapshot(descriptorBytes, database)
	if err != nil {
		return SnapshotManifest{}, nil, nil, StateSnapshotDescriptor{}, err
	}
	if descriptor.Root.Hex() != manifest.EVMStateRoot {
		return SnapshotManifest{}, nil, nil, StateSnapshotDescriptor{}, ErrSnapshotCorrupt
	}
	return manifest, bitcoinSnapshot, reopened, descriptor, nil
}
