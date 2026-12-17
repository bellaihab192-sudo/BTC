package execution

import (
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
)

var (
	ErrEVMBlockPayloadLimit = errors.New("EVM block transaction payload exceeds limits")
	ErrDuplicateEVMTransaction = errors.New("duplicate EVM transaction in block payload")
)

const (
	MaxEVMBlockTransactions = 256
	MaxEVMBlockPayloadBytes = 2 * 1024 * 1024
)

// DecodeBlockTransactions validates the bounded, ordered raw transaction
// payload committed by a BTC block. It preserves consensus order and rejects
// duplicates before any state transition is attempted. A Chain ID must be
// supplied explicitly; this function never selects production network rules.
func DecodeBlockTransactions(rawTransactions [][]byte, expectedChainID *big.Int) ([]*SignedTransaction, error) {
	if expectedChainID == nil || expectedChainID.Sign() <= 0 || expectedChainID.BitLen() > 256 {
		return nil, ErrInvalidSignedTransaction
	}
	if len(rawTransactions) > MaxEVMBlockTransactions {
		return nil, ErrEVMBlockPayloadLimit
	}
	total := 0
	seen := make(map[common.Hash]struct{}, len(rawTransactions))
	decoded := make([]*SignedTransaction, 0, len(rawTransactions))
	for _, raw := range rawTransactions {
		if len(raw) == 0 || len(raw) > MaxSignedTransactionBytes || total > MaxEVMBlockPayloadBytes-len(raw) {
			return nil, ErrEVMBlockPayloadLimit
		}
		total += len(raw)
		tx, err := DecodeSignedTransaction(raw, expectedChainID)
		if err != nil {
			return nil, err
		}
		if _, exists := seen[tx.Hash]; exists {
			return nil, ErrDuplicateEVMTransaction
		}
		seen[tx.Hash] = struct{}{}
		decoded = append(decoded, tx)
	}
	return decoded, nil
}
