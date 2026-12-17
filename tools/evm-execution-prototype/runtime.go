// Package execution is an isolated EVM bytecode-call prototype.
 //
 // It deliberately does not implement Ethereum transaction admission, fee
 // settlement, receipts, persistence, block commitments, or Bitcoin consensus.
 // Callers must supply the exact chain rules and deterministic block context.
package execution

import (
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	gethcore "github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

var ErrInvalidContext = errors.New("invalid EVM execution context")

type Result struct {
	Output    []byte
	GasLeft   uint64
	StateRoot common.Hash
}

// Call executes deployed bytecode against the supplied EVM StateDB.
// This is an execution primitive for differential testing, not a block
// transaction processor. It never supplies a default Chain ID or fork schedule.
func Call(
	stateDB *state.StateDB,
	chainConfig *params.ChainConfig,
	blockContext vm.BlockContext,
	txContext vm.TxContext,
	caller common.Address,
	contract common.Address,
	input []byte,
	gas uint64,
	value *uint256.Int,
) (Result, error) {
	if stateDB == nil || chainConfig == nil || chainConfig.ChainID == nil ||
		chainConfig.ChainID.Sign() <= 0 || blockContext.BlockNumber == nil ||
		blockContext.Difficulty == nil || blockContext.BaseFee == nil ||
		blockContext.CanTransfer == nil || blockContext.Transfer == nil ||
		blockContext.GetHash == nil || txContext.GasPrice == nil ||
		value == nil || gas == 0 {
		return Result{}, ErrInvalidContext
	}

	evm := vm.NewEVM(blockContext, txContext, stateDB, chainConfig, vm.Config{NoBaseFee: true})
	output, gasLeft, execErr := evm.Call(vm.AccountRef(caller), contract, input, gas, value)
	root := stateDB.IntermediateRoot(chainConfig.IsEIP158(blockContext.BlockNumber))
	return Result{
		Output:    append([]byte(nil), output...),
		GasLeft:   gasLeft,
		StateRoot: root,
	}, execErr
}

// TestBlockContext creates no network-dependent values. Production code must
// construct its own context from a validated canonical BTC block.
func TestBlockContext(number uint64, timestamp uint64, gasLimit uint64, coinbase common.Address) vm.BlockContext {
	random := common.Hash{}
	return vm.BlockContext{
		CanTransfer: gethcore.CanTransfer,
		Transfer:    gethcore.Transfer,
		GetHash:     func(uint64) common.Hash { return common.Hash{} },
		Coinbase:    coinbase,
		GasLimit:    gasLimit,
		BlockNumber: new(big.Int).SetUint64(number),
		Time:        timestamp,
		Difficulty:  new(big.Int),
		BaseFee:     new(big.Int),
		BlobBaseFee: new(big.Int),
		Random:      &random,
	}
}
