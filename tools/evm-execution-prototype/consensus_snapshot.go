package execution

import (
	"encoding/json"
	"errors"

	"github.com/ethereum/go-ethereum/core/state"
)

// validConsensusSnapshotPayload binds the manifest's declared EVM root to the
// exact persisted trie descriptor carried in the EVM payload.
func validConsensusSnapshotPayload(manifest SnapshotManifest, encoded []byte) bool {
	var descriptor StateSnapshotDescriptor
	if len(encoded) == 0 || json.Unmarshal(encoded, &descriptor) != nil {
		return false
	}
	return descriptor.Version == 1 &&
		descriptor.Root != ([32]byte{}) &&
		descriptor.Root.Hex() == manifest.EVMStateRoot
}

// PublishCommittedConsensusSnapshot commits the candidate trie, then publishes
// a paired generation whose manifest binds the trie root and immutable profile
// fingerprint. A failed bundle publication leaves only an unreachable trie
// generation; it does not advance CURRENT.
func PublishCommittedConsensusSnapshot(
	root, expectedParent, newTip string,
	bitcoinSnapshot []byte,
	candidate *state.StateDB,
	database state.Database,
	blockNumber uint64,
	deleteEmptyObjects bool,
	profileFingerprint string,
) error {
	if !validSnapshotDigest(profileFingerprint) {
		return errors.New("invalid EVM consensus profile fingerprint")
	}
	if len(bitcoinSnapshot) == 0 {
		return ErrInvalidStateCommit
	}
	descriptor, _, err := PersistStateSnapshot(candidate, database, blockNumber, deleteEmptyObjects)
	if err != nil {
		return err
	}
	return PublishConsensusSnapshot(root, expectedParent, newTip, bitcoinSnapshot, descriptor, profileFingerprint)
}
