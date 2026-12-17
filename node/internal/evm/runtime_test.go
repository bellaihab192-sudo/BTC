package execution

import (
	"bytes"
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	gethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/holiman/uint256"
)

var (
	testCaller   = common.HexToAddress("0x1000000000000000000000000000000000000001")
	testContract = common.HexToAddress("0x2000000000000000000000000000000000000002")
)

func testChainConfig() *params.ChainConfig {
	// Chain ID 1337 and the all-dev fork schedule are test fixtures only.
	cfg := *params.AllDevChainProtocolChanges
	cfg.ChainID = big.NewInt(1337)
	return &cfg
}

func newState(t *testing.T, code []byte) *state.StateDB {
	t.Helper()
	db, err := state.New(gethtypes.EmptyRootHash, state.NewDatabaseForTesting())
	if err != nil {
		t.Fatal(err)
	}
	db.SetBalance(testCaller, uint256.NewInt(1_000_000_000), tracing.BalanceChangeUnspecified)
	db.SetCode(testContract, code)
	return db
}

func execute(t *testing.T, db *state.StateDB, cfg *params.ChainConfig) (Result, error) {
	t.Helper()
	block := TestBlockContext(1, 1, 10_000_000, common.Address{})
	tx := vm.TxContext{Origin: testCaller, GasPrice: new(big.Int), BlobFeeCap: new(big.Int)}
	return Call(db, cfg, block, tx, testCaller, testContract, nil, 500_000, uint256.NewInt(0))
}

func TestEVMExecutesBytecodeAndProducesDeterministicOutputAndRoot(t *testing.T) {
	// PUSH1 2; PUSH1 3; ADD; MSTORE(0); RETURN(32 bytes).
	code := []byte{0x60, 0x02, 0x60, 0x03, 0x01, 0x60, 0x00, 0x52, 0x60, 0x20, 0x60, 0x00, 0xf3}
	cfg := testChainConfig()
	first, err := execute(t, newState(t, code), cfg)
	if err != nil {
		t.Fatalf("first EVM call failed: %v", err)
	}
	second, err := execute(t, newState(t, code), cfg)
	if err != nil {
		t.Fatalf("second EVM call failed: %v", err)
	}
	want := common.LeftPadBytes(big.NewInt(5).Bytes(), 32)
	if !bytes.Equal(first.Output, want) {
		t.Fatalf("EVM output = %x, want %x", first.Output, want)
	}
	if first.GasLeft != second.GasLeft {
		t.Fatalf("gas differs: %d != %d", first.GasLeft, second.GasLeft)
	}
	if first.StateRoot != second.StateRoot {
		t.Fatalf("state root differs: %s != %s", first.StateRoot, second.StateRoot)
	}
}

func TestEVMStorageWriteChangesStateRoot(t *testing.T) {
	// PUSH1 1; PUSH1 0; SSTORE; STOP.
	db := newState(t, []byte{0x60, 0x01, 0x60, 0x00, 0x55, 0x00})
	before := db.IntermediateRoot(true)
	result, err := execute(t, db, testChainConfig())
	if err != nil {
		t.Fatalf("SSTORE execution failed: %v", err)
	}
	if result.StateRoot == before {
		t.Fatal("state root did not change after SSTORE")
	}
	if got := db.GetState(testContract, common.Hash{}); got != common.BigToHash(big.NewInt(1)) {
		t.Fatalf("storage slot 0 = %s, want 1", got)
	}
}

func TestEVMRevertRollsBackContractState(t *testing.T) {
	// PUSH1 0; PUSH1 0; REVERT.
	db := newState(t, []byte{0x60, 0x00, 0x60, 0x00, 0xfd})
	before := db.IntermediateRoot(true)
	result, err := execute(t, db, testChainConfig())
	if !errors.Is(err, vm.ErrExecutionReverted) {
		t.Fatalf("error = %v, want execution reverted", err)
	}
	if result.StateRoot != before {
		t.Fatalf("reverted call changed state root: %s != %s", result.StateRoot, before)
	}
}

func TestCallRequiresExplicitChainAndBlockContext(t *testing.T) {
	db := newState(t, []byte{0x00})
	block := TestBlockContext(1, 1, 100_000, common.Address{})
	tx := vm.TxContext{Origin: testCaller, GasPrice: new(big.Int)}
	_, err := Call(db, nil, block, tx, testCaller, testContract, nil, 50_000, uint256.NewInt(0))
	if !errors.Is(err, ErrInvalidContext) {
		t.Fatalf("error = %v, want ErrInvalidContext", err)
	}
}
