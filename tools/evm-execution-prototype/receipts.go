package execution

import (
	"errors"
	"math"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/trie"
)

var ErrInvalidBlockArtifacts = errors.New("invalid EVM block artifacts")

// BlockArtifacts contains canonical Ethereum transaction and receipt
// commitments derived from the exact ordered transactions and their execution
// results. It is an isolated prototype output, not yet a Bitcoin header field.
type BlockArtifacts struct {
	TransactionsRoot common.Hash
	ReceiptsRoot     common.Hash
	LogsBloom        types.Bloom
	GasUsed          uint64
	Receipts         types.Receipts
}

// AssembleBlockArtifacts constructs typed receipts and canonical trie roots.
// Transactions and results must be in the same consensus execution order.
func AssembleBlockArtifacts(
	transactions types.Transactions,
	applied []AppliedTransaction,
) (BlockArtifacts, error) {
	if len(transactions) != len(applied) {
		return BlockArtifacts{}, ErrInvalidBlockArtifacts
	}

	receipts := make(types.Receipts, len(transactions))
	var cumulativeGas uint64
	for i, tx := range transactions {
		result := applied[i]
		if tx == nil || result.TxHash != tx.Hash() ||
			result.EffectiveGasPrice == nil || result.EffectiveGasPrice.Sign() < 0 ||
			math.MaxUint64-cumulativeGas < result.GasUsed {
			return BlockArtifacts{}, ErrInvalidBlockArtifacts
		}
		cumulativeGas += result.GasUsed

		status := uint64(types.ReceiptStatusFailed)
		if result.Success {
			status = types.ReceiptStatusSuccessful
		}
		receipt := &types.Receipt{
			Type:              tx.Type(),
			Status:            status,
			CumulativeGasUsed: cumulativeGas,
			TxHash:            tx.Hash(),
			GasUsed:           result.GasUsed,
			EffectiveGasPrice: new(big.Int).Set(result.EffectiveGasPrice),
			Logs:              cloneReceiptLogs(result.Logs),
		}
		if result.Success && result.ContractAddress != nil && tx.To() == nil {
			receipt.ContractAddress = *result.ContractAddress
		}
		receipts[i] = receipt
	}

	return BlockArtifacts{
		TransactionsRoot: types.DeriveSha(transactions, trie.NewStackTrie(nil)),
		ReceiptsRoot:     types.DeriveSha(receipts, trie.NewStackTrie(nil)),
		LogsBloom:        types.CreateBloom(receipts),
		GasUsed:          cumulativeGas,
		Receipts:         receipts,
	}, nil
}

func cloneReceiptLogs(logs []*types.Log) []*types.Log {
	cloned := make([]*types.Log, len(logs))
	for i, entry := range logs {
		if entry == nil {
			continue
		}
		copyLog := *entry
		copyLog.Topics = append([]common.Hash(nil), entry.Topics...)
		copyLog.Data = append([]byte(nil), entry.Data...)
		cloned[i] = &copyLog
	}
	return cloned
}
