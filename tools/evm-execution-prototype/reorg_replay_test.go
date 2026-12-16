package execution

import (
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/tracing"
)

// This models the state-selection boundary needed by a reorg: competing
// children are always executed from their common parent. A losing candidate
// is discarded; the winning candidate is replayable without inheriting any
// writes from the losing branch.
func TestCompetingBranchesReplayFromCommonParent(t *testing.T) {
	cfg := testChainConfig()
	contract := common.HexToAddress("0x9000000000000000000000000000000000000009")
	branchATx, senderA := makeSignedCall(t, cfg, 0, contract, nil)
	branchBTx, senderB := makeSignedCall(t, cfg, 0, contract, nil)

	parent := newFundedState(t, senderA, contract, []byte{0x00})
	parent.SetBalance(senderB, parent.GetBalance(senderA), tracing.BalanceChangeUnspecified)
	parentRoot := parent.IntermediateRoot(true)
	blockA := TestBlockContext(10, 10, 10_000_000, common.Address{})
	blockB := TestBlockContext(10, 10, 10_000_000, common.Address{})

	candidateA, err := ExecuteBlock(parent, cfg, blockA, []*SignedTransaction{branchATx})
	if err != nil {
		t.Fatalf("execute branch A: %v", err)
	}
	candidateB, err := ExecuteBlock(parent, cfg, blockB, []*SignedTransaction{branchBTx})
	if err != nil {
		t.Fatalf("execute branch B from common parent: %v", err)
	}
	if candidateA.StateRoot == candidateB.StateRoot {
		t.Fatal("competing branches unexpectedly produced identical state roots")
	}
	if got := parent.IntermediateRoot(true); got != parentRoot {
		t.Fatalf("competing branch execution mutated common parent: %s != %s", got, parentRoot)
	}

	// Replaying the selected branch from the same parent must reproduce every
	// EVM commitment; candidate A remains disposable and is never a parent.
	replayedB, err := ExecuteBlock(parent, cfg, blockB, []*SignedTransaction{branchBTx})
	if err != nil {
		t.Fatalf("replay selected branch B: %v", err)
	}
	if replayedB.StateRoot != candidateB.StateRoot ||
		replayedB.Artifacts.TransactionsRoot != candidateB.Artifacts.TransactionsRoot ||
		replayedB.Artifacts.ReceiptsRoot != candidateB.Artifacts.ReceiptsRoot {
		t.Fatal("selected branch replay changed its consensus commitments")
	}
	if got := candidateA.State.GetNonce(senderA); got != 1 {
		t.Fatalf("losing branch candidate unexpectedly changed: nonce=%d", got)
	}
	if got := candidateB.State.GetNonce(senderA); got != 0 {
		t.Fatalf("selected branch inherited losing branch state: sender A nonce=%d", got)
	}
	if got := candidateB.State.GetNonce(senderB); got != 1 {
		t.Fatalf("selected branch sender B nonce=%d, want 1", got)
	}
}
