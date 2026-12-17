package execution

import (
	"errors"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
)

// ErrInvalidStateCommit is returned when the candidate or its backing
// database is unavailable.
var ErrInvalidStateCommit = errors.New("invalid EVM state commit")

// CommitCandidate persists an already-validated EVM candidate into the
// caller-owned geth state database and commits its trie nodes to the backing
// trie database. The caller must invoke this only after the containing BTC
// block has passed every native consensus check and has been selected as the
// canonical branch.
//
// The database must be configured with durable storage by the node. This
// helper does not create a database, select a canonical tip, write BTC block
// metadata, or make the BTC block and EVM trie commit one cross-database
// transaction. If trie commit fails, the caller must not publish the returned
// root as canonical and must recover from the previous canonical root.
func CommitCandidate(
	candidate *state.StateDB,
	database state.Database,
	blockNumber uint64,
	deleteEmptyObjects bool,
) (common.Hash, error) {
	if candidate == nil || database == nil || database.TrieDB() == nil {
		return common.Hash{}, ErrInvalidStateCommit
	}

	root, err := candidate.Commit(blockNumber, deleteEmptyObjects)
	if err != nil {
		return common.Hash{}, err
	}
	if err := database.TrieDB().Commit(root, false); err != nil {
		return common.Hash{}, err
	}
	return root, nil
}
