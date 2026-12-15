package types

import (
	"errors"
	"math/big"
	"testing"
)

func validTx() DynamicFeeTx {
	return DynamicFeeTx{
		Type: DynamicFeeTxType, ChainID: big.NewInt(90001), Nonce: 1,
		MaxPriorityFeePerGas: big.NewInt(2), MaxFeePerGas: big.NewInt(10),
		GasLimit: 21000, Value: big.NewInt(1),
		YParity: 0, R: big.NewInt(1), S: big.NewInt(1),
	}
}

func TestValidateDynamicFeeTx(t *testing.T) {
	tx := validTx()
	if err := tx.Validate(big.NewInt(90001)); err != nil {
		t.Fatalf("valid envelope rejected: %v", err)
	}
}

func TestRejectWrongChainID(t *testing.T) {
	tx := validTx()
	if err := tx.Validate(big.NewInt(90002)); !errors.Is(err, ErrInvalidChainID) {
		t.Fatalf("expected chain ID rejection, got %v", err)
	}
}

func TestRejectMissingExpectedChainID(t *testing.T) {
	tx := validTx()
	if err := tx.Validate(nil); !errors.Is(err, ErrInvalidChainID) {
		t.Fatalf("expected missing network config rejection, got %v", err)
	}
}

func TestRejectFeeCapBelowTip(t *testing.T) {
	tx := validTx()
	tx.MaxFeePerGas = big.NewInt(1)
	if err := tx.Validate(big.NewInt(90001)); !errors.Is(err, ErrInvalidField) {
		t.Fatalf("expected fee validation error, got %v", err)
	}
}

func TestRejectHighS(t *testing.T) {
	tx := validTx()
	tx.S = new(big.Int).Set(secp256k1HalfN)
	tx.S.Add(tx.S, big.NewInt(1))
	if err := tx.Validate(big.NewInt(90001)); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected high-S rejection, got %v", err)
	}
}

func TestRejectOversizedCalldata(t *testing.T) {
	tx := validTx()
	tx.Data = make([]byte, MaxCalldataBytes+1)
	if err := tx.Validate(big.NewInt(90001)); !errors.Is(err, ErrInvalidField) {
		t.Fatalf("expected calldata size rejection, got %v", err)
	}
}

func TestRejectUnsupportedEnvelope(t *testing.T) {
	tx := validTx()
	tx.Type = 0x01
	if err := tx.Validate(big.NewInt(90001)); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("expected unsupported type error, got %v", err)
	}
}

func TestValidateChainID(t *testing.T) {
	if err := ValidateChainID(big.NewInt(1)); err != nil {
		t.Fatal(err)
	}
	if err := ValidateChainID(big.NewInt(0)); !errors.Is(err, ErrInvalidChainID) {
		t.Fatalf("expected zero chain ID rejection, got %v", err)
	}
}
