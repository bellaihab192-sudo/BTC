package execution

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
)

var (
	ErrInvalidSignedTransaction = errors.New("invalid signed EVM transaction")
	ErrWrongTransactionChainID  = errors.New("EVM transaction Chain ID mismatch")
	ErrUnsupportedTransaction   = errors.New("unsupported EVM transaction type")
)

const (
	MaxSignedTransactionBytes = 256 * 1024
	MaxSignedCalldataBytes    = 128 * 1024
)

// SignedTransaction is a validated EIP-1559 envelope. Validation here is
// stateless: nonce, balance, block gas, base fee, and execution are checked by
// the canonical block transition, not by this decoder.
type SignedTransaction struct {
	Raw      []byte
	Tx       *types.Transaction
	Sender   common.Address
	Hash     common.Hash
	ChainID  *big.Int
}

// DecodeSignedTransaction parses a canonical signed EIP-1559 transaction and
// recovers its sender against the explicitly supplied production/test config.
// It intentionally has no default Chain ID and rejects legacy/type-1/blob txs.
func DecodeSignedTransaction(raw []byte, expectedChainID *big.Int) (*SignedTransaction, error) {
	if expectedChainID == nil || expectedChainID.Sign() <= 0 || expectedChainID.BitLen() > 256 {
		return nil, fmt.Errorf("%w: expected Chain ID must be explicitly configured", ErrInvalidSignedTransaction)
	}
	if len(raw) < 2 || len(raw) > MaxSignedTransactionBytes || raw[0] != types.DynamicFeeTxType {
		return nil, ErrUnsupportedTransaction
	}
	var tx types.Transaction
	if err := tx.UnmarshalBinary(raw); err != nil {
		return nil, fmt.Errorf("%w: decode: %v", ErrInvalidSignedTransaction, err)
	}
	if tx.Type() != types.DynamicFeeTxType {
		return nil, ErrUnsupportedTransaction
	}
	if tx.ChainId() == nil || tx.ChainId().Cmp(expectedChainID) != 0 {
		return nil, ErrWrongTransactionChainID
	}
	if tx.Gas() == 0 || len(tx.Data()) > MaxSignedCalldataBytes ||
		tx.GasFeeCap().Sign() < 0 || tx.GasTipCap().Sign() < 0 ||
		tx.GasFeeCap().Cmp(tx.GasTipCap()) < 0 || tx.Value().Sign() < 0 {
		return nil, ErrInvalidSignedTransaction
	}
	sender, err := types.Sender(types.LatestSignerForChainID(expectedChainID), &tx)
	if err != nil {
		return nil, fmt.Errorf("%w: sender recovery: %v", ErrInvalidSignedTransaction, err)
	}
	// The geth conversion is used as a second independent structural check.
	if _, err := core.TransactionToMessage(&tx, types.LatestSignerForChainID(expectedChainID), nil); err != nil {
		return nil, fmt.Errorf("%w: message conversion: %v", ErrInvalidSignedTransaction, err)
	}
	return &SignedTransaction{
		Raw: append([]byte(nil), raw...),
		Tx: &tx,
		Sender: sender,
		Hash: tx.Hash(),
		ChainID: new(big.Int).Set(tx.ChainId()),
	}, nil
}
