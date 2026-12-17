package execution

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/state"
		"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
)

var ErrInvalidBlockContext = errors.New("invalid EVM block transition context")

// AppliedTransaction is the deterministic result of applying one admitted
// transaction to the caller-owned canonical state. StateRoot is an intermediate
// root after this transaction; it is not, by itself, a BTC block commitment.
type AppliedTransaction struct {
	TxHash            common.Hash
	Sender            common.Address
	ContractAddress   *common.Address
	Success           bool
	GasUsed           uint64
	EffectiveGasPrice *big.Int
	ReturnData        []byte
	Logs              []*types.Log
	StateRoot         common.Hash
}

// ApplySignedTransaction executes one signed EIP-1559 transaction against a
// caller-supplied state and canonical block context. geth performs nonce,
// balance, intrinsic gas, base-fee, and block-gas validation and gas settlement.
// The caller must pass one shared block GasPool, serialize calls in block order,
// and own block-level rollback.
func ApplySignedTransaction(
	admitted *SignedTransaction,
	stateDB *state.StateDB,
	chainConfig *params.ChainConfig,
	blockContext vm.BlockContext,
	gasPool *core.GasPool,
	txIndex int,
) (AppliedTransaction, error) {
	if admitted == nil || admitted.Tx == nil || stateDB == nil ||
		chainConfig == nil || chainConfig.ChainID == nil ||
		admitted.ChainID == nil || admitted.ChainID.Cmp(chainConfig.ChainID) != 0 ||
		blockContext.BlockNumber == nil || blockContext.BlockNumber.Sign() < 0 ||
		blockContext.Difficulty == nil || blockContext.BaseFee == nil ||
		blockContext.GasLimit == 0 || blockContext.CanTransfer == nil ||
		blockContext.Transfer == nil || blockContext.GetHash == nil || gasPool == nil || txIndex < 0 {
		return AppliedTransaction{}, ErrInvalidBlockContext
	}
	tx := admitted.Tx
	if tx.ChainId().Cmp(chainConfig.ChainID) != 0 || tx.Type() != types.DynamicFeeTxType {
		return AppliedTransaction{}, ErrWrongTransactionChainID
	}
	rules := chainConfig.Rules(blockContext.BlockNumber, blockContext.Random != nil, blockContext.Time)
	signer := types.LatestSignerForChainID(chainConfig.ChainID)
	msg, err := core.TransactionToMessage(tx, signer, blockContext.BaseFee)
	if err != nil {
		return AppliedTransaction{}, fmt.Errorf("%w: %v", ErrInvalidSignedTransaction, err)
	}
	if tx.GasFeeCap().Cmp(blockContext.BaseFee) < 0 {
		return AppliedTransaction{}, fmt.Errorf("%w: fee cap below base fee", ErrInvalidSignedTransaction)
	}
	stateDB.SetTxContext(tx.Hash(), txIndex)
	stateDB.Prepare(rules, msg.From, blockContext.Coinbase, tx.To(), vm.ActivePrecompiles(rules), tx.AccessList())
	snapshot := stateDB.Snapshot()
	evm := vm.NewEVM(blockContext, core.NewEVMTxContext(msg), stateDB, chainConfig, vm.Config{})
	execResult, err := core.ApplyMessage(evm, msg, gasPool)
	if err != nil {
		stateDB.RevertToSnapshot(snapshot)
		return AppliedTransaction{}, fmt.Errorf("EVM transaction rejected by state transition: %w", err)
	}
	stateDB.Finalise(rules.IsEIP158)
	var contractAddress *common.Address
	if tx.To() == nil && !execResult.Failed() {
		addr := cryptoCreateAddress(msg.From, tx.Nonce())
		contractAddress = &addr
	}
	logs := stateDB.GetLogs(tx.Hash(), blockContext.BlockNumber.Uint64(), common.Hash{})
	copiedLogs := make([]*types.Log, len(logs))
	for i, entry := range logs {
		clone := *entry
		clone.Topics = append([]common.Hash(nil), entry.Topics...)
		clone.Data = append([]byte(nil), entry.Data...)
		copiedLogs[i] = &clone
	}
	return AppliedTransaction{
		TxHash: tx.Hash(), Sender: msg.From, ContractAddress: contractAddress,
		Success: !execResult.Failed(), GasUsed: execResult.UsedGas,
		EffectiveGasPrice: new(big.Int).Set(msg.GasPrice),
		ReturnData: append([]byte(nil), execResult.ReturnData...),
		Logs: copiedLogs,
		StateRoot: stateDB.IntermediateRoot(rules.IsEIP158),
	}, nil
}

func cryptoCreateAddress(sender common.Address, nonce uint64) common.Address {
	return crypto.CreateAddress(sender, nonce)
}
