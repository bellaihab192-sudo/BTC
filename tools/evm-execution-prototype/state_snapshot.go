package execution

import (
	"encoding/json"
	"errors"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
)

// StateSnapshotDescriptor is the durable reference needed to reopen a committed
// geth trie. The trie nodes live in the caller-owned state.Database; this
// descriptor is suitable for inclusion in the paired BTC/EVM snapshot bundle.
type StateSnapshotDescriptor struct {
	Version     uint64      `json:"version"`
	BlockNumber uint64      `json:"block_number"`
	Root        common.Hash `json:"root"`
}

var ErrInvalidStateSnapshot = errors.New("invalid EVM state snapshot descriptor")

// PersistStateSnapshot commits the candidate trie and returns a versioned,
// reopenable root descriptor. Callers must not publish the descriptor as
// canonical until the containing BTC block has passed native consensus.
func PersistStateSnapshot(candidate *state.StateDB, database state.Database, blockNumber uint64, deleteEmptyObjects bool) ([]byte, common.Hash, error) {
	root, err := CommitCandidate(candidate, database, blockNumber, deleteEmptyObjects)
	if err != nil {
		return nil, common.Hash{}, err
	}
	descriptor := StateSnapshotDescriptor{Version: 1, BlockNumber: blockNumber, Root: root}
	encoded, err := json.Marshal(descriptor)
	if err != nil {
		return nil, common.Hash{}, err
	}
	return encoded, root, nil
}

// OpenStateSnapshot verifies the descriptor version and reopens the exact
// committed trie root from the caller's durable geth database.
func OpenStateSnapshot(encoded []byte, database state.Database) (*state.StateDB, StateSnapshotDescriptor, error) {
	if database == nil || len(encoded) == 0 {
		return nil, StateSnapshotDescriptor{}, ErrInvalidStateSnapshot
	}
	var descriptor StateSnapshotDescriptor
	if err := json.Unmarshal(encoded, &descriptor); err != nil {
		return nil, StateSnapshotDescriptor{}, err
	}
	if descriptor.Version != 1 || descriptor.Root == (common.Hash{}) || descriptor.Root == types.EmptyRootHash {
		return nil, StateSnapshotDescriptor{}, ErrInvalidStateSnapshot
	}
	reopened, err := state.New(descriptor.Root, database)
	if err != nil {
		return nil, StateSnapshotDescriptor{}, err
	}
	return reopened, descriptor, nil
}
