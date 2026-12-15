package execution

import (
	"github.com/ethereum/go-ethereum/core/state"
)

// PublishCommittedStateSnapshot persists candidate trie nodes first, then
// publishes the BTC snapshot together with the versioned EVM root descriptor.
// If bundle publication fails, the committed trie root is an unreachable
// orphan: CURRENT remains on the previous generation. This is intentionally
// not a cross-database transaction and must only be called after native BTC
// consensus has accepted the candidate block.
func PublishCommittedStateSnapshot(
	root, expectedParent, newTip string,
	bitcoinSnapshot []byte,
	candidate *state.StateDB,
	database state.Database,
	blockNumber uint64,
	deleteEmptyObjects bool,
) error {
	if len(bitcoinSnapshot) == 0 {
		return ErrInvalidStateCommit
	}
	descriptor, _, err := PersistStateSnapshot(candidate, database, blockNumber, deleteEmptyObjects)
	if err != nil {
		return err
	}
	return PublishSnapshot(root, expectedParent, newTip, bitcoinSnapshot, descriptor)
}

// OpenPublishedStateSnapshot verifies the CURRENT bundle digests and reopens
// the exact Geth trie root referenced by its EVM descriptor.
func OpenPublishedStateSnapshot(root string, database state.Database) (SnapshotManifest, []byte, *state.StateDB, StateSnapshotDescriptor, error) {
	manifest, bitcoinSnapshot, descriptorBytes, err := ReadPublishedSnapshot(root)
	if err != nil {
		return SnapshotManifest{}, nil, nil, StateSnapshotDescriptor{}, err
	}
	reopened, descriptor, err := OpenStateSnapshot(descriptorBytes, database)
	if err != nil {
		return SnapshotManifest{}, nil, nil, StateSnapshotDescriptor{}, err
	}
	if descriptor.BlockNumber == 0 && manifest.NewTip == "" {
		return SnapshotManifest{}, nil, nil, StateSnapshotDescriptor{}, ErrInvalidStateSnapshot
	}
	return manifest, bitcoinSnapshot, reopened, descriptor, nil
}
