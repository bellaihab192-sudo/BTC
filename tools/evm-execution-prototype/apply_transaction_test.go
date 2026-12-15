package execution

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

func makeSignedCall(t *testing.T, cfg *params.ChainConfig, nonce uint64, to common.Address, data []byte) (*SignedTransaction, common.Address) {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	sender := crypto.PubkeyToAddress(key.PublicKey)
	tx := types.NewTx(&types.DynamicFeeTx{
		ChainID: new(big.Int).Set(cfg.ChainID),
		Nonce: nonce,
		GasTipCap: big.NewInt(2_000_000_000),
		GasFeeCap: big.NewInt(30_000_000_000),
		Gas: 500_000,
		To: &to,
		Value: new(big.Int),
		Data: append([]byte(nil), data...),
	})
	signed, err := types.SignTx(tx, types.LatestSignerForChainID(cfg.ChainID), key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := signed.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	admitted, err := DecodeSignedTransaction(raw, cfg.ChainID)
	if err != nil {
		t.Fatal(err)
	}
	return admitted, sender
}

func newFundedState(t *testing.T, sender, contract common.Address, code []byte) *state.StateDB {
	t.Helper()
	db, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	if err != nil {
		t.Fatal(err)
	}
	db.SetBalance(sender, uint256.MustFromBig(big.NewInt(100_000_000_000_000_000)), tracing.BalanceChangeUnspecified)
	db.SetCode(contract, code)
	return db
}

func TestApplySignedTransactionExecutesAndSettles(t *testing.T) {
	cfg := testChainConfig()
	contract := common.HexToAddress("0x3000000000000000000000000000000000000003")
	// PUSH1 1; PUSH1 0; SSTORE; STOP.
	admitted, sender := makeSignedCall(t, cfg, 0, contract, nil)
	db := newFundedState(t, sender, contract, []byte{0x60, 0x01, 0x60, 0x00, 0x55, 0x00})
	block := TestBlockContext(1, 1, 10_000_000, common.Address{})
	pool := new(core.GasPool).AddGas(block.GasLimit)
	result, err := ApplySignedTransaction(admitted, db, cfg, block, pool, 0)
	if err != nil {
		t.Fatalf("ApplySignedTransaction: %v", err)
	}
	if !result.Success || result.GasUsed == 0 || result.TxHash != admitted.Hash {
		t.Fatalf("unexpected applied result: success=%v gas=%d hash=%s", result.Success, result.GasUsed, result.TxHash)
	}
	if got := db.GetState(contract, common.Hash{}); got != common.BigToHash(big.NewInt(1)) {
		t.Fatalf("storage slot 0 = %s, want 1", got)
	}
	if got := db.GetNonce(sender); got != 1 {
		t.Fatalf("sender nonce = %d, want 1", got)
	}
	if result.EffectiveGasPrice == nil || result.EffectiveGasPrice.Sign() <= 0 {
		t.Fatal("effective gas price was not calculated")
	}
}

func TestApplySignedTransactionRejectsNonceAndPreservesState(t *testing.T) {
	cfg := testChainConfig()
	contract := common.HexToAddress("0x4000000000000000000000000000000000000004")
	admitted, sender := makeSignedCall(t, cfg, 1, contract, nil)
	db := newFundedState(t, sender, contract, []byte{0x00})
	before := db.IntermediateRoot(true)
	block := TestBlockContext(1, 1, 10_000_000, common.Address{})
	pool := new(core.GasPool).AddGas(block.GasLimit)
	if _, err := ApplySignedTransaction(admitted, db, cfg, block, pool, 0); err == nil {
		t.Fatal("expected nonce mismatch to reject transaction")
	}
	if got := db.GetNonce(sender); got != 0 {
		t.Fatalf("rejected transaction changed nonce: %d", got)
	}
	if got := db.IntermediateRoot(true); got != before {
		t.Fatalf("rejected transaction changed state root: %s != %s", got, before)
	}
}

func TestApplySignedTransactionRejectsWrongConfiguredChain(t *testing.T) {
	cfg := testChainConfig()
	contract := common.HexToAddress("0x5000000000000000000000000000000000000005")
	admitted, sender := makeSignedCall(t, cfg, 0, contract, nil)
	db := newFundedState(t, sender, contract, []byte{0x00})
	other := *cfg
	other.ChainID = big.NewInt(1338)
	block := TestBlockContext(1, 1, 10_000_000, common.Address{})
	pool := new(core.GasPool).AddGas(block.GasLimit)
	if _, err := ApplySignedTransaction(admitted, db, &other, block, pool, 0); err == nil {
		t.Fatal("expected configured Chain ID mismatch")
	}
}
