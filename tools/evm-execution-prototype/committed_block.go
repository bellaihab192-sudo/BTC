package execution

import (
	"math/big"

	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
)

// ExecuteCommittedBlock is the single deterministic pipeline for a candidate
// BTC block's EVM payload: bounded decode, ordered execution, then exact
// commitment comparison. It returns no candidate state unless every stage
// succeeds. The caller supplies consensus-selected chain rules and BTC-derived
// block context; this helper intentionally invents neither.
func ExecuteCommittedBlock(
	parentState *state.StateDB,
	chainConfig *params.ChainConfig,
	blockContext vm.BlockContext,
	rawTransactions [][]byte,
	expectedChainID *big.Int,
	expected BlockCommitment,
) (ExecutedBlock, error) {
	transactions, err := DecodeBlockTransactions(rawTransactions, expectedChainID)
	if err != nil {
		return ExecutedBlock{}, err
	}
	candidate, err := ExecuteBlock(parentState, chainConfig, blockContext, transactions)
	if err != nil {
		return ExecutedBlock{}, err
	}
	if err := ValidateBlockCommitment(expected, candidate); err != nil {
		return ExecutedBlock{}, err
	}
	return candidate, nil
}
