package execution

import (
	"errors"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
)

var (
	ErrInvalidBlockTransition = errors.New("invalid EVM block transition")
	ErrBlockTransactionOrder  = errors.New("EVM block transaction order or identity mismatch")
)

// ExecutedBlock is a disposable result of executing one complete EVM
// transaction list. State is a copy of the supplied parent state: callers
// must persist/commit it only after the containing BTC block has passed every
// native consensus check. Discard it on any later validation failure.
type ExecutedBlock struct {
	State      *state.StateDB
	StateRoot  common.Hash
	Artifacts  BlockArtifacts
}

// ExecuteBlock copies the parent state, applies transactions serially in the
// supplied consensus order with one shared block gas pool, and derives receipts
// and roots. A failure returns no candidate state, so partial execution cannot
// be mistaken for a committed block. This function does not write to disk,
// choose a Chain ID, or modify a BTC block header.
func ExecuteBlock(
	parentState *state.StateDB,
	chainConfig *params.ChainConfig,
	blockContext vm.BlockContext,
	transactions []*SignedTransaction,
) (ExecutedBlock, error) {
	if parentState == nil || chainConfig == nil || chainConfig.ChainID == nil ||
		chainConfig.ChainID.Sign() <= 0 || blockContext.BlockNumber == nil ||
		blockContext.BlockNumber.Sign() < 0 || blockContext.Difficulty == nil ||
		blockContext.BaseFee == nil || blockContext.GasLimit == 0 ||
		blockContext.CanTransfer == nil || blockContext.Transfer == nil ||
		blockContext.GetHash == nil {
		return ExecutedBlock{}, ErrInvalidBlockTransition
	}

	working := parentState.Copy()
	gasPool := new(core.GasPool).AddGas(blockContext.GasLimit)
	gethTransactions := make(types.Transactions, len(transactions))
	applied := make([]AppliedTransaction, len(transactions))

	for i, admitted := range transactions {
		if admitted == nil || admitted.Tx == nil || admitted.ChainID == nil ||
			admitted.Hash != admitted.Tx.Hash() || admitted.Hash == (common.Hash{}) ||
			admitted.ChainID.Cmp(chainConfig.ChainID) != 0 ||
			admitted.Tx.ChainId().Cmp(chainConfig.ChainID) != 0 {
			return ExecutedBlock{}, ErrBlockTransactionOrder
		}
		gethTransactions[i] = admitted.Tx
		result, err := ApplySignedTransaction(admitted, working, chainConfig, blockContext, gasPool, i)
		if err != nil {
			return ExecutedBlock{}, err
		}
		applied[i] = result
	}

	artifacts, err := AssembleBlockArtifacts(gethTransactions, applied)
	if err != nil {
		return ExecutedBlock{}, err
	}
	if artifacts.GasUsed > blockContext.GasLimit {
		return ExecutedBlock{}, ErrInvalidBlockTransition
	}
	rules := chainConfig.Rules(blockContext.BlockNumber, blockContext.Random != nil, blockContext.Time)
	root := working.IntermediateRoot(rules.IsEIP158)
	return ExecutedBlock{State: working, StateRoot: root, Artifacts: artifacts}, nil
}
