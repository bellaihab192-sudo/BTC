package execution

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/tracing"
)

func TestExecuteBlockIsDeterministicOnParentCopy(t *testing.T) {
	cfg := testChainConfig()
	contract := common.HexToAddress("0x6000000000000000000000000000000000000006")
	tx, sender := makeSignedCall(t, cfg, 0, contract, nil)
	parent := newFundedState(t, sender, contract, []byte{0x00})
	block := TestBlockContext(7, 7, 10_000_000, common.Address{})

	first, err := ExecuteBlock(parent, cfg, block, []*SignedTransaction{tx})
	if err != nil {
		t.Fatalf("first ExecuteBlock: %v", err)
	}
	second, err := ExecuteBlock(parent, cfg, block, []*SignedTransaction{tx})
	if err != nil {
		t.Fatalf("second ExecuteBlock: %v", err)
	}
	if first.StateRoot != second.StateRoot ||
		first.Artifacts.TransactionsRoot != second.Artifacts.TransactionsRoot ||
		first.Artifacts.ReceiptsRoot != second.Artifacts.ReceiptsRoot ||
		first.Artifacts.GasUsed != second.Artifacts.GasUsed {
		t.Fatal("replaying the same block on the same parent produced different commitments")
	}
	if got := parent.GetNonce(sender); got != 0 {
		t.Fatalf("candidate execution mutated parent state nonce: %d", got)
	}
	if got := first.State.GetNonce(sender); got != 1 {
		t.Fatalf("candidate state nonce = %d, want 1", got)
	}
	if len(first.Artifacts.Receipts) != 1 {
		t.Fatalf("receipt count = %d, want 1", len(first.Artifacts.Receipts))
	}
}

func TestExecuteBlockDiscardsPartialStateOnRejectedTransaction(t *testing.T) {
	cfg := testChainConfig()
	contract := common.HexToAddress("0x7000000000000000000000000000000000000007")
	valid, firstSender := makeSignedCall(t, cfg, 0, contract, nil)
	invalid, secondSender := makeSignedCall(t, cfg, 1, contract, nil)
	parent := newFundedState(t, firstSender, contract, []byte{0x00})
	parent.SetBalance(secondSender, parent.GetBalance(firstSender), tracing.BalanceChangeUnspecified)
	before := parent.IntermediateRoot(true)
	block := TestBlockContext(8, 8, 10_000_000, common.Address{})

	if _, err := ExecuteBlock(parent, cfg, block, []*SignedTransaction{valid, invalid}); err == nil {
		t.Fatal("expected invalid second transaction to reject the entire candidate block")
	}
	if got := parent.GetNonce(firstSender); got != 0 {
		t.Fatalf("failed block leaked first transaction nonce into parent: %d", got)
	}
	if got := parent.IntermediateRoot(true); got != before {
		t.Fatalf("failed block mutated parent state root: %s != %s", got, before)
	}
}

func TestExecuteBlockRejectsWrongChainBeforeExecution(t *testing.T) {
	cfg := testChainConfig()
	contract := common.HexToAddress("0x8000000000000000000000000000000000000008")
	tx, sender := makeSignedCall(t, cfg, 0, contract, nil)
	parent := newFundedState(t, sender, contract, []byte{0x00})
	beforeRoot := parent.IntermediateRoot(true)
	other := *cfg
	other.ChainID = big.NewInt(1338)
	if _, err := ExecuteBlock(parent, &other, TestBlockContext(9, 9, 10_000_000, common.Address{}), []*SignedTransaction{tx}); err == nil {
		t.Fatal("expected wrong configured Chain ID to reject block")
	}
	if got := parent.GetNonce(sender); got != 0 {
		t.Fatalf("wrong-Chain-ID rejection mutated parent nonce: %d", got)
	}
	if got := parent.IntermediateRoot(true); got != beforeRoot {
		t.Fatalf("wrong-Chain-ID rejection mutated parent root: %s != %s", got, beforeRoot)
	}
}
