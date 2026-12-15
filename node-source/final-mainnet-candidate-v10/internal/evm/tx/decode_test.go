package tx

import (
	"bytes"
	"errors"
	"math/big"
	"testing"

	secp256k1 "github.com/decred/dcrd/dcrec/secp256k1/v4"
	secpECDSA "github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

func TestDecodeAndRecoverEIP1559Signer(t *testing.T) {
	privateBytes := make([]byte, 32)
	privateBytes[31] = 1
	privateKey := secp256k1.PrivKeyFromBytes(privateBytes)
	chainID := big.NewInt(1337) // test fixture only; no network Chain ID is selected.
	to := bytes.Repeat([]byte{0x11}, 20)
	data := []byte{0xde, 0xad, 0xbe, 0xef}
	raw := signedType2Fixture(t, privateKey, chainID, to, data)

	got, err := DecodeAndRecover(raw, chainID)
	if err != nil {
		t.Fatalf("DecodeAndRecover: %v", err)
	}
	wantHash := keccak256(raw)
	if got.Hash != wantHash {
		t.Fatalf("transaction hash = %x, want %x", got.Hash, wantHash)
	}
	wantPub := privateKey.PubKey().SerializeUncompressed()
	wantAddressHash := keccak256(wantPub[1:])
	var wantAddress [20]byte
	copy(wantAddress[:], wantAddressHash[12:])
	if got.Sender != wantAddress {
		t.Fatalf("sender = %x, want %x", got.Sender, wantAddress)
	}
	if got.Nonce != 7 || got.GasLimit != 50000 || got.Value.Cmp(big.NewInt(123456)) != 0 {
		t.Fatalf("decoded transaction fields are incorrect: nonce=%d gas=%d value=%s", got.Nonce, got.GasLimit, got.Value)
	}
	if !bytes.Equal(got.To, to) || !bytes.Equal(got.Data, data) {
		t.Fatal("decoded recipient or calldata does not match fixture")
	}
	if got.ChainID.Cmp(chainID) != 0 {
		t.Fatalf("chain ID = %s, want %s", got.ChainID, chainID)
	}
	if len(got.AccessList) != 1 || len(got.AccessList[0].StorageKeys) != 1 {
		t.Fatalf("access list not decoded: %+v", got.AccessList)
	}
	if got.AccessList[0].Address[0] != 0x22 || got.AccessList[0].StorageKeys[0][0] != 0x33 {
		t.Fatal("access list address or storage key does not match fixture")
	}
}

func TestDecodeAndRecoverRejectsMismatchedChainID(t *testing.T) {
	privateBytes := make([]byte, 32)
	privateBytes[31] = 2
	raw := signedType2Fixture(t, secp256k1.PrivKeyFromBytes(privateBytes), big.NewInt(1337), nil, nil)
	_, err := DecodeAndRecover(raw, big.NewInt(1338))
	if !errors.Is(err, ErrChainID) {
		t.Fatalf("error = %v, want ErrChainID", err)
	}
}

func TestDecodeAndRecoverRejectsLegacyAndMalformedPayloads(t *testing.T) {
	_, err := DecodeAndRecover([]byte{0xf8, 0x00}, big.NewInt(1))
	if !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("legacy type error = %v, want ErrUnsupportedType", err)
	}
	_, err = DecodeAndRecover([]byte{DynamicFeeTxType, 0xf8, 0x01, 0x00}, big.NewInt(1))
	if !errors.Is(err, ErrMalformed) {
		t.Fatalf("malformed RLP error = %v, want ErrMalformed", err)
	}
	_, err = DecodeAndRecover(bytes.Repeat([]byte{0x02}, MaxRawBytes+1), big.NewInt(1))
	if !errors.Is(err, ErrMalformed) {
		t.Fatalf("oversized raw tx error = %v, want ErrMalformed", err)
	}
	_, err = DecodeAndRecover([]byte{DynamicFeeTxType, 0xc0}, nil)
	if !errors.Is(err, ErrChainID) {
		t.Fatalf("nil expected chain ID error = %v, want ErrChainID", err)
	}
}

func TestDecodeAndRecoverRejectsHighS(t *testing.T) {
	privateBytes := make([]byte, 32)
	privateBytes[31] = 3
	privateKey := secp256k1.PrivKeyFromBytes(privateBytes)
	chainID := big.NewInt(1337)
	raw := signedType2Fixture(t, privateKey, chainID, nil, nil)

	top, _, err := decodeRLP(raw[1:])
	if err != nil {
		t.Fatal(err)
	}
	fields, err := decodeList(top.payload)
	if err != nil {
		t.Fatal(err)
	}
	_, sErr := decodeBigInt(fields[11])
	if sErr != nil {
		t.Fatal(sErr)
	}
	s, _ := decodeBigInt(fields[11])
	highS := new(big.Int).Sub(secpOrder, s)
	fieldsRaw := make([][]byte, 0, len(fields))
	for i, field := range fields {
		if i == 11 {
			fieldsRaw = append(fieldsRaw, rlpEncodeBytes(highS.Bytes()))
		} else {
			fieldsRaw = append(fieldsRaw, field.raw)
		}
	}
	mutated := append([]byte{DynamicFeeTxType}, encodeRLPListRaw(fieldsRaw)...)
	_, err = DecodeAndRecover(mutated, chainID)
	if !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("high-S error = %v, want ErrInvalidSignature", err)
	}
}

func signedType2Fixture(t *testing.T, key *secp256k1.PrivateKey, chainID *big.Int, to, data []byte) []byte {
	t.Helper()
	accessEntry := encodeRLPListRaw([][]byte{
		rlpEncodeBytes(bytes.Repeat([]byte{0x22}, 20)),
		encodeRLPListRaw([][]byte{rlpEncodeBytes(bytes.Repeat([]byte{0x33}, 32))}),
	})
	accessList := encodeRLPListRaw([][]byte{accessEntry})
	fields := [][]byte{
		rlpEncodeBytes(chainID.Bytes()),
		rlpEncodeBytes(new(big.Int).SetUint64(7).Bytes()),
		rlpEncodeBytes(big.NewInt(2_000_000_000).Bytes()),
		rlpEncodeBytes(big.NewInt(30_000_000_000).Bytes()),
		rlpEncodeBytes(new(big.Int).SetUint64(50_000).Bytes()),
		rlpEncodeBytes(to),
		rlpEncodeBytes(big.NewInt(123456).Bytes()),
		rlpEncodeBytes(data),
		accessList,
	}
	unsigned := append([]byte{DynamicFeeTxType}, encodeRLPListRaw(fields)...)
	hash := keccak256(unsigned)
	compact := secpECDSA.SignCompact(key, hash[:], false)
	parity := compact[0] - 27
	if parity > 1 {
		t.Fatalf("test signer produced unsupported recovery id %d", parity)
	}
	fields = append(fields,
		rlpEncodeBytes(new(big.Int).SetUint64(uint64(parity)).Bytes()),
		rlpEncodeBytes(new(big.Int).SetBytes(compact[1:33]).Bytes()),
		rlpEncodeBytes(new(big.Int).SetBytes(compact[33:65]).Bytes()),
	)
	return append([]byte{DynamicFeeTxType}, encodeRLPListRaw(fields)...)
}

func rlpEncodeBytes(value []byte) []byte {
	if len(value) == 1 && value[0] < 0x80 {
		return append([]byte(nil), value...)
	}
	if len(value) <= 55 {
		return append([]byte{byte(0x80 + len(value))}, value...)
	}
	length := encodeLength(uint64(len(value)))
	out := []byte{byte(0xb7 + len(length))}
	out = append(out, length...)
	return append(out, value...)
}
