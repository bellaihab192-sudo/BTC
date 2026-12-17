package execution

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestExecuteCommittedBlockRunsDecodeExecuteAndVerify(t *testing.T) {
	cfg := testChainConfig()
	to := common.HexToAddress("0xb00000000000000000000000000000000000000b")
	tx, sender := makeSignedCall(t, cfg, 0, to, nil)
	raw, err := tx.Tx.MarshalBinary()
	if err != nil { t.Fatal(err) }
	parent := newFundedState(t, sender, to, []byte{0x00})
	ctx := TestBlockContext(21, 21, 10_000_000, common.Address{})
	decoded, err := DecodeBlockTransactions([][]byte{raw}, big.NewInt(1337))
	if err != nil { t.Fatal(err) }
	expectedCandidate, err := ExecuteBlock(parent, cfg, ctx, decoded)
	if err != nil { t.Fatal(err) }
	commitment := BlockCommitment{
		StateRoot: expectedCandidate.StateRoot,
		TransactionsRoot: expectedCandidate.Artifacts.TransactionsRoot,
		ReceiptsRoot: expectedCandidate.Artifacts.ReceiptsRoot,
		LogsBloom: expectedCandidate.Artifacts.LogsBloom,
		GasUsed: expectedCandidate.Artifacts.GasUsed,
	}
	got, err := ExecuteCommittedBlock(parent, cfg, ctx, [][]byte{raw}, big.NewInt(1337), commitment)
	if err != nil { t.Fatal(err) }
	if got.StateRoot != commitment.StateRoot { t.Fatal("verified candidate root changed") }
}

func TestExecuteCommittedBlockReturnsNoCandidateOnCommitmentMismatch(t *testing.T) {
	cfg := testChainConfig()
	to := common.HexToAddress("0xc00000000000000000000000000000000000000c")
	tx, sender := makeSignedCall(t, cfg, 0, to, nil)
	raw, err := tx.Tx.MarshalBinary()
	if err != nil { t.Fatal(err) }
	parent := newFundedState(t, sender, to, []byte{0x00})
	parentRoot := parent.IntermediateRoot(true)
	_, err = ExecuteCommittedBlock(parent, cfg, TestBlockContext(22, 22, 10_000_000, common.Address{}),
		[][]byte{raw}, big.NewInt(1337), BlockCommitment{})
	if !errors.Is(err, ErrEVMCommitmentMismatch) {
		t.Fatalf("error = %v, want commitment mismatch", err)
	}
	if got := parent.IntermediateRoot(true); got != parentRoot {
		t.Fatal("failed candidate execution mutated parent state")
	}
}

func TestExecuteCommittedBlockRejectsWrongChainIDBeforeExecution(t *testing.T) {
	cfg := testChainConfig()
	to := common.HexToAddress("0xd00000000000000000000000000000000000000d")
	tx, sender := makeSignedCall(t, cfg, 0, to, nil)
	raw, err := tx.Tx.MarshalBinary()
	if err != nil { t.Fatal(err) }
	parent := newFundedState(t, sender, to, []byte{0x00})
	_, err = ExecuteCommittedBlock(parent, cfg, TestBlockContext(23, 23, 10_000_000, common.Address{}),
		[][]byte{raw}, big.NewInt(999), BlockCommitment{})
	if err == nil { t.Fatal("wrong Chain ID accepted") }
}
