package execution

import (
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/holiman/uint256"
)

func TestCommitCandidateCanReopenCommittedRoot(t *testing.T) {
	database := state.NewDatabaseForTesting()
	parent, err := state.New(types.EmptyRootHash, database)
	if err != nil {
		t.Fatalf("open parent state: %v", err)
	}
	candidate := parent.Copy()
	account := common.HexToAddress("0x00000000000000000000000000000000000000a1")
	candidate.SetBalance(account, uint256.NewInt(12345), tracing.BalanceChangeUnspecified)

	expectedRoot := candidate.IntermediateRoot(false)
	root, err := CommitCandidate(candidate, database, 1, false)
	if err != nil {
		t.Fatalf("commit candidate: %v", err)
	}
	if root != expectedRoot {
		t.Fatalf("committed root mismatch: got %s want %s", root, expectedRoot)
	}

	reopened, err := state.New(root, database)
	if err != nil {
		t.Fatalf("reopen committed root: %v", err)
	}
	if got := reopened.GetBalance(account); got.Cmp(uint256.NewInt(12345)) != 0 {
		t.Fatalf("reopened balance mismatch: got %s", got)
	}
	if got := parent.GetBalance(account); !got.IsZero() {
		t.Fatalf("parent state was modified: got balance %s", got)
	}
}

func TestCommitCandidateRejectsNilInputs(t *testing.T) {
	database := state.NewDatabaseForTesting()
	if _, err := CommitCandidate(nil, database, 1, false); err != ErrInvalidStateCommit {
		t.Fatalf("nil candidate error = %v", err)
	}
	if _, err := CommitCandidate(nil, nil, 1, false); err != ErrInvalidStateCommit {
		t.Fatalf("nil inputs error = %v", err)
	}
}
