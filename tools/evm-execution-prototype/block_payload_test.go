package execution

import (
	"errors"
	"math/big"
	"testing"
)

func TestDecodeBlockTransactionsPreservesOrder(t *testing.T) {
	chainID := big.NewInt(1337)
	first := signedType2Fixture(t, chainID)
	second := signedType2Fixture(t, chainID)
	got, err := DecodeBlockTransactions([][]byte{first, second}, chainID)
	if err != nil { t.Fatal(err) }
	if len(got) != 2 || got[0].Hash == got[1].Hash {
		t.Fatal("decoded transaction order or identity was not preserved")
	}
}

func TestDecodeBlockTransactionsRejectsDuplicate(t *testing.T) {
	chainID := big.NewInt(1337)
	raw := signedType2Fixture(t, chainID)
	_, err := DecodeBlockTransactions([][]byte{raw, raw}, chainID)
	if !errors.Is(err, ErrDuplicateEVMTransaction) {
		t.Fatalf("error = %v, want duplicate transaction", err)
	}
}

func TestDecodeBlockTransactionsRequiresExplicitChainID(t *testing.T) {
	_, err := DecodeBlockTransactions(nil, nil)
	if !errors.Is(err, ErrInvalidSignedTransaction) {
		t.Fatalf("error = %v, want explicit Chain ID error", err)
	}
}

func TestDecodeBlockTransactionsEnforcesCountAndTotalBytes(t *testing.T) {
	tooMany := make([][]byte, MaxEVMBlockTransactions+1)
	if _, err := DecodeBlockTransactions(tooMany, big.NewInt(1337)); !errors.Is(err, ErrEVMBlockPayloadLimit) {
		t.Fatalf("count error = %v", err)
	}
	oversized := make([]byte, MaxEVMBlockPayloadBytes+1)
	if _, err := DecodeBlockTransactions([][]byte{oversized}, big.NewInt(1337)); !errors.Is(err, ErrEVMBlockPayloadLimit) {
		t.Fatalf("size error = %v", err)
	}
}
