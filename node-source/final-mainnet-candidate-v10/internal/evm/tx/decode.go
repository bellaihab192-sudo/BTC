// Package tx implements bounded, deterministic decoding and signer recovery
// for EIP-1559 type-2 envelopes. It does not choose a network Chain ID and is
// not wired into block consensus or a transaction pool.
package tx

import (
	"errors"
	"fmt"
	"math/big"

	secpECDSA "github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
	"golang.org/x/crypto/sha3"
)

const (
	DynamicFeeTxType byte = 0x02
	MaxRawBytes           = 256 * 1024
	MaxCalldataBytes      = 128 * 1024
	MaxAccessAddresses    = 1024
	MaxStorageKeys        = 1024
)

var (
	ErrMalformed          = errors.New("malformed EVM transaction")
	ErrUnsupportedType    = errors.New("unsupported EVM transaction type")
	ErrChainID            = errors.New("missing or mismatched EVM Chain ID")
	ErrInvalidSignature   = errors.New("invalid EVM signature")
	ErrInvalidTransaction = errors.New("invalid EVM transaction fields")
	secpOrder, _          = new(big.Int).SetString("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEBAAEDCE6AF48A03BBFD25E8CD0364141", 16)
	secpHalfOrder         = new(big.Int).Rsh(new(big.Int).Set(secpOrder), 1)
	uint256Limit          = new(big.Int).Lsh(big.NewInt(1), 256)
)

// Decoded is a verified type-2 transaction envelope. All integer values are
// copied and owned by the returned value. Sender is the recovered 20-byte
// Ethereum account address. No account balance or nonce state is consulted.
type Decoded struct {
	Raw                   []byte
	ChainID              *big.Int
	Nonce                uint64
	MaxPriorityFeePerGas *big.Int
	MaxFeePerGas         *big.Int
	GasLimit              uint64
	To                    []byte // empty for contract creation
	Value                 *big.Int
	Data                  []byte
	AccessList            []AccessTuple
	YParity               uint8
	R                     *big.Int
	S                     *big.Int
	Sender                [20]byte
	Hash                  [32]byte
	SigningHash           [32]byte
}

type AccessTuple struct {
	Address     [20]byte
	StorageKeys [][32]byte
}

type rlpItem struct {
	isList  bool
	payload []byte
	raw     []byte
}

// DecodeAndRecover accepts only a canonical EIP-1559 type-2 envelope. The
// expected Chain ID must be supplied by reviewed network configuration; this
// package deliberately has no default and cannot activate an EVM network.
func DecodeAndRecover(raw []byte, expectedChainID *big.Int) (*Decoded, error) {
	if expectedChainID == nil || expectedChainID.Sign() <= 0 || expectedChainID.Cmp(uint256Limit) >= 0 {
		return nil, ErrChainID
	}
	if len(raw) < 2 || len(raw) > MaxRawBytes {
		return nil, ErrMalformed
	}
	if raw[0] != DynamicFeeTxType {
		return nil, ErrUnsupportedType
	}
	top, rest, err := decodeRLP(raw[1:])
	if err != nil || len(rest) != 0 || !top.isList {
		return nil, ErrMalformed
	}
	fields, err := decodeList(top.payload)
	if err != nil || len(fields) != 12 {
		return nil, ErrMalformed
	}

	chainID, err := decodeBigInt(fields[0])
	if err != nil || chainID.Sign() <= 0 || chainID.Cmp(expectedChainID) != 0 {
		return nil, ErrChainID
	}
	nonce, err := decodeUint64(fields[1])
	if err != nil {
		return nil, ErrInvalidTransaction
	}
	tip, err := decodeBigInt(fields[2])
	if err != nil {
		return nil, ErrInvalidTransaction
	}
	maxFee, err := decodeBigInt(fields[3])
	if err != nil || maxFee.Cmp(tip) < 0 {
		return nil, ErrInvalidTransaction
	}
	gasLimit, err := decodeUint64(fields[4])
	if err != nil || gasLimit == 0 {
		return nil, ErrInvalidTransaction
	}
	if fields[5].isList || (len(fields[5].payload) != 0 && len(fields[5].payload) != 20) {
		return nil, ErrInvalidTransaction
	}
	if fields[6].isList {
		return nil, ErrInvalidTransaction
	}
	value, err := decodeBigInt(fields[6])
	if err != nil {
		return nil, ErrInvalidTransaction
	}
	if fields[7].isList || len(fields[7].payload) > MaxCalldataBytes {
		return nil, ErrInvalidTransaction
	}
	if !fields[8].isList {
		return nil, ErrInvalidTransaction
	}
	accessList, err := decodeAccessList(fields[8])
	if err != nil {
		return nil, err
	}
	parity, err := decodeUint64(fields[9])
	if err != nil || parity > 1 {
		return nil, ErrInvalidSignature
	}
	r, err := decodeBigInt(fields[10])
	if err != nil || r.Sign() <= 0 || r.Cmp(secpOrder) >= 0 {
		return nil, ErrInvalidSignature
	}
	s, err := decodeBigInt(fields[11])
	if err != nil || s.Sign() <= 0 || s.Cmp(secpOrder) >= 0 || s.Cmp(secpHalfOrder) > 0 {
		return nil, ErrInvalidSignature
	}

	// EIP-1559 signing payload: type byte followed by the RLP list of the first
	// nine fields (chain ID through access list), excluding yParity/r/s.
	unsignedItems := make([][]byte, 0, 9)
	for _, field := range fields[:9] {
		unsignedItems = append(unsignedItems, field.raw)
	}
	unsigned := append([]byte{DynamicFeeTxType}, encodeRLPListRaw(unsignedItems)...)
	signingHash := keccak256(unsigned)

	var compact [65]byte
	compact[0] = byte(27 + 4 + parity) // Decred compact format: compressed pubkey + recovery id.
	r.FillBytes(compact[1:33])
	s.FillBytes(compact[33:65])
	pub, _, err := secpECDSA.RecoverCompact(compact[:], signingHash[:])
	if err != nil {
		return nil, fmt.Errorf("%w: public-key recovery failed", ErrInvalidSignature)
	}
	uncompressed := pub.SerializeUncompressed()
	if len(uncompressed) != 65 || uncompressed[0] != 0x04 {
		return nil, fmt.Errorf("%w: invalid recovered public key", ErrInvalidSignature)
	}
	addressHash := keccak256(uncompressed[1:])
	var sender [20]byte
	copy(sender[:], addressHash[12:])

	txHash := keccak256(raw)
	decoded := &Decoded{
		Raw: append([]byte(nil), raw...), ChainID: chainID, Nonce: nonce, MaxPriorityFeePerGas: tip,
		MaxFeePerGas: maxFee, GasLimit: gasLimit, To: append([]byte(nil), fields[5].payload...),
		Value: value, Data: append([]byte(nil), fields[7].payload...), AccessList: accessList,
		YParity: uint8(parity), R: r, S: s, Sender: sender, Hash: txHash, SigningHash: signingHash,
	}
	return decoded, nil
}

func decodeAccessList(item rlpItem) ([]AccessTuple, error) {
	entries, err := decodeList(item.payload)
	if err != nil || len(entries) > MaxAccessAddresses {
		return nil, ErrInvalidTransaction
	}
	out := make([]AccessTuple, 0, len(entries))
	for _, entry := range entries {
		if !entry.isList {
			return nil, ErrInvalidTransaction
		}
		parts, err := decodeList(entry.payload)
		if err != nil || len(parts) != 2 || parts[0].isList || len(parts[0].payload) != 20 || !parts[1].isList {
			return nil, ErrInvalidTransaction
		}
		keys, err := decodeList(parts[1].payload)
		if err != nil || len(keys) > MaxStorageKeys {
			return nil, ErrInvalidTransaction
		}
		tuple := AccessTuple{}
		copy(tuple.Address[:], parts[0].payload)
		for _, key := range keys {
			if key.isList || len(key.payload) != 32 {
				return nil, ErrInvalidTransaction
			}
			var storageKey [32]byte
			copy(storageKey[:], key.payload)
			tuple.StorageKeys = append(tuple.StorageKeys, storageKey)
		}
		out = append(out, tuple)
	}
	return out, nil
}

func decodeBigInt(item rlpItem) (*big.Int, error) {
	if item.isList || len(item.payload) > 32 || (len(item.payload) > 0 && item.payload[0] == 0) {
		return nil, ErrMalformed
	}
	return new(big.Int).SetBytes(item.payload), nil
}

func decodeUint64(item rlpItem) (uint64, error) {
	n, err := decodeBigInt(item)
	if err != nil || !n.IsUint64() {
		return 0, ErrMalformed
	}
	return n.Uint64(), nil
}

func decodeList(payload []byte) ([]rlpItem, error) {
	items := make([]rlpItem, 0)
	for len(payload) > 0 {
		item, rest, err := decodeRLP(payload)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
		payload = rest
	}
	return items, nil
}

func decodeRLP(input []byte) (rlpItem, []byte, error) {
	if len(input) == 0 {
		return rlpItem{}, nil, ErrMalformed
	}
	prefix := input[0]
	if prefix <= 0x7f {
		return rlpItem{payload: input[:1], raw: input[:1]}, input[1:], nil
	}
	if prefix <= 0xb7 {
		length := int(prefix - 0x80)
		if len(input) < 1+length {
			return rlpItem{}, nil, ErrMalformed
		}
		payload := input[1 : 1+length]
		if length == 1 && payload[0] < 0x80 {
			return rlpItem{}, nil, ErrMalformed
		}
		return rlpItem{payload: payload, raw: input[:1+length]}, input[1+length:], nil
	}
	if prefix <= 0xbf {
		length, offset, err := decodeLongLength(input, int(prefix-0xb7))
		if err != nil || length < 56 || length > len(input)-offset {
			return rlpItem{}, nil, ErrMalformed
		}
		end := offset + length
		return rlpItem{payload: input[offset:end], raw: input[:end]}, input[end:], nil
	}
	if prefix <= 0xf7 {
		length := int(prefix - 0xc0)
		if len(input) < 1+length {
			return rlpItem{}, nil, ErrMalformed
		}
		end := 1 + length
		return rlpItem{isList: true, payload: input[1:end], raw: input[:end]}, input[end:], nil
	}
	length, offset, err := decodeLongLength(input, int(prefix-0xf7))
	if err != nil || length < 56 || length > len(input)-offset {
		return rlpItem{}, nil, ErrMalformed
	}
	end := offset + length
	return rlpItem{isList: true, payload: input[offset:end], raw: input[:end]}, input[end:], nil
}

func decodeLongLength(input []byte, lengthBytes int) (int, int, error) {
	if lengthBytes < 1 || lengthBytes > 8 || len(input) < 1+lengthBytes || input[1] == 0 {
		return 0, 0, ErrMalformed
	}
	var length uint64
	for _, b := range input[1 : 1+lengthBytes] {
		length = (length << 8) | uint64(b)
	}
	if length > uint64(^uint(0)>>1) {
		return 0, 0, ErrMalformed
	}
	return int(length), 1 + lengthBytes, nil
}

func encodeRLPListRaw(items [][]byte) []byte {
	payload := make([]byte, 0)
	for _, item := range items {
		payload = append(payload, item...)
	}
	if len(payload) <= 55 {
		return append([]byte{byte(0xc0 + len(payload))}, payload...)
	}
	length := encodeLength(uint64(len(payload)))
	out := []byte{byte(0xf7 + len(length))}
	out = append(out, length...)
	return append(out, payload...)
}

func encodeLength(length uint64) []byte {
	var buf [8]byte
	for i := 7; i >= 0 && length > 0; i-- {
		buf[i] = byte(length)
		length >>= 8
	}
	first := 0
	for first < len(buf) && buf[first] == 0 {
		first++
	}
	return append([]byte(nil), buf[first:]...)
}

func keccak256(data []byte) [32]byte {
	h := sha3.NewLegacyKeccak256()
	_, _ = h.Write(data)
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}
