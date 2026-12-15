package tx

import (
	"bytes"
	"encoding/hex"
	"errors"
	"math/big"
	"testing"

	secp256k1 "github.com/decred/dcrd/dcrec/secp256k1/v4"
	secpECDSA "github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

// TestDecodeAndRecoverPublishedSepoliaVector checks an independently published
// signed EIP-1559 transaction example. The source publishes the raw envelope,
// recovered sender, and transaction hash; this is a test fixture only and is
// deliberately bound to Sepolia Chain ID 11155111, never a production setting.
// Source: Mastering Ethereum, 2nd edition, transaction example (block 7135937).
func TestDecodeAndRecoverPublishedSepoliaVector(t *testing.T) {
	const rawHex = "02f87583aa36a714847735940085174876e8008303000094b0920c523d582040f2bcb1bd7fb1c7c1ecebdb34865af3107a400080c001a03f8ed18cb03ee0fe3fbc3f0a7477a2f68db6ec84450e77e702b82a3f2c873aa4a0205c4f6a16ea8ad13a148cc3105814cd4a6860cd26a771651199c85ccb7c7f0f"
	raw, err := hex.DecodeString(rawHex)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeAndRecover(raw, big.NewInt(11155111))
	if err != nil {
		t.Fatalf("DecodeAndRecover published Sepolia vector: %v", err)
	}
	if got.Sender != mustAddress(t, "7e41354afe84800680ceb104c5fc99ecb98a25f0") {
		t.Fatalf("recovered sender = %x, want published Sepolia sender", got.Sender)
	}
	if got.Hash != mustHash(t, "07bfbeb337e19763a1f74d989dae2953807dcb06822354cfefb16405a11beb93") {
		t.Fatalf("transaction hash = %x, want published transaction hash", got.Hash)
	}
	if got.ChainID.Cmp(big.NewInt(11155111)) != 0 || got.Nonce != 20 || got.GasLimit != 196608 {
		t.Fatalf("decoded chain/nonce/gas = %s/%d/%d", got.ChainID, got.Nonce, got.GasLimit)
	}
	wantTo := mustAddress(t, "b0920c523d582040f2bcb1bd7fb1c7c1ecebdb34")
	if !bytes.Equal(got.To, wantTo[:]) {
		t.Fatalf("recipient = %x, want published recipient", got.To)
	}
	if got.Value.Cmp(new(big.Int).SetUint64(111803116266496)) != 0 {
		t.Fatalf("value = %s, want 1125899906842624 wei", got.Value)
	}
	if len(got.AccessList) != 0 || len(got.Data) != 0 || got.YParity != 1 {
		t.Fatalf("unexpected access list/data/parity: access=%d data=%x parity=%d", len(got.AccessList), got.Data, got.YParity)
	}
}

func mustAddress(t *testing.T, value string) [20]byte {
	t.Helper()
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != 20 {
		t.Fatalf("invalid address fixture %q", value)
	}
	var out [20]byte
	copy(out[:], decoded)
	return out
}

func mustHash(t *testing.T, value string) [32]byte {
	t.Helper()
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != 32 {
		t.Fatalf("invalid hash fixture %q", value)
	}
	var out [32]byte
	copy(out[:], decoded)
	return out
}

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
