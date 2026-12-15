// Package types defines the consensus-neutral EVM transaction envelope model.
// It deliberately does not select a network Chain ID or perform signature recovery.
package types

import (
	"errors"
	"fmt"
	"math/big"
)

const (
	DynamicFeeTxType       byte = 0x02
	MaxCalldataBytes            = 128 * 1024
	MaxAccessListAddresses      = 1024
	MaxStorageKeysPerAddress    = 1024
)

var (
	ErrUnsupportedType = errors.New("unsupported EVM transaction type")
	ErrInvalidChainID  = errors.New("invalid or mismatched EVM chain ID")
	ErrInvalidField    = errors.New("invalid EVM transaction field")
	ErrInvalidSignature = errors.New("invalid EVM signature scalar")
	uint256Limit = new(big.Int).Lsh(big.NewInt(1), 256)
	secp256k1N, _ = new(big.Int).SetString("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEBAAEDCE6AF48A03BBFD25E8CD0364141", 16)
	secp256k1HalfN = new(big.Int).Rsh(new(big.Int).Set(secp256k1N), 1)
)

// AccessTuple is one EIP-2930 access-list entry.
type AccessTuple struct {
	Address     [20]byte
	StorageKeys [][32]byte
}

// DynamicFeeTx is the decoded payload of an EIP-1559 type-2 transaction.
// R, S and YParity are retained for a later, separately tested signer-recovery layer.
type DynamicFeeTx struct {
	Type                 byte
	ChainID              *big.Int
	Nonce                uint64
	MaxPriorityFeePerGas *big.Int
	MaxFeePerGas         *big.Int
	GasLimit             uint64
	To                   *[20]byte // nil means contract creation
	Value                *big.Int
	Data                 []byte
	AccessList           []AccessTuple
	YParity              uint8
	R                    *big.Int
	S                    *big.Int
}

// Validate checks structural and network-domain invariants. expectedChainID must
// come from an explicitly reviewed network configuration; this package has no default.
func (tx DynamicFeeTx) Validate(expectedChainID *big.Int) error {
	if tx.Type != DynamicFeeTxType {
		return ErrUnsupportedType
	}
	if !validUint256(expectedChainID) || expectedChainID.Sign() == 0 ||
		!validUint256(tx.ChainID) || tx.ChainID.Sign() == 0 ||
		tx.ChainID.Cmp(expectedChainID) != 0 {
		return ErrInvalidChainID
	}
	if tx.GasLimit == 0 || !validUint256(tx.Value) ||
		!validUint256(tx.MaxFeePerGas) || !validUint256(tx.MaxPriorityFeePerGas) ||
		tx.MaxFeePerGas.Cmp(tx.MaxPriorityFeePerGas) < 0 {
		return ErrInvalidField
	}
	if len(tx.Data) > MaxCalldataBytes || len(tx.AccessList) > MaxAccessListAddresses {
		return ErrInvalidField
	}
	for _, entry := range tx.AccessList {
		if len(entry.StorageKeys) > MaxStorageKeysPerAddress {
			return ErrInvalidField
		}
	}
	if tx.YParity > 1 || !validSignatureScalar(tx.R) || !validSignatureScalar(tx.S) {
		return ErrInvalidSignature
	}
	// EIP-2 low-S rule; recovery and sender derivation are intentionally separate.
	if tx.S.Cmp(secp256k1HalfN) > 0 {
		return ErrInvalidSignature
	}
	return nil
}

func validUint256(v *big.Int) bool {
	return v != nil && v.Sign() >= 0 && v.Cmp(uint256Limit) < 0
}

func validSignatureScalar(v *big.Int) bool {
	return v != nil && v.Sign() > 0 && v.Cmp(secp256k1N) < 0
}

// ValidateChainID is useful to validate network configuration before constructing
// a transaction pool. Zero and values outside uint256 are never accepted.
func ValidateChainID(chainID *big.Int) error {
	if !validUint256(chainID) || chainID.Sign() == 0 {
		return fmt.Errorf("%w: expected a positive uint256", ErrInvalidChainID)
	}
	return nil
}
