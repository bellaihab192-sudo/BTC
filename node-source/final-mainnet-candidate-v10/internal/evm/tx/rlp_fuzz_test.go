package tx

import (
	"encoding/hex"
	"math/big"
	"testing"

	secp256k1 "github.com/decred/dcrd/dcrec/secp256k1/v4"
)

func TestLegacyKeccak256KnownVector(t *testing.T) {
	got := keccak256(nil)
	want, _ := hex.DecodeString("c5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470")
	if string(got[:]) != string(want) {
		t.Fatalf("Keccak-256(empty) = %x, want %x", got, want)
	}
}

func TestRLPRejectsNonCanonicalEncodings(t *testing.T) {
	cases := [][]byte{
		{0x81, 0x01},       // single byte below 0x80 must encode as itself
		{0xb8, 0x01, 0x80}, // long string form is forbidden for payloads shorter than 56 bytes
		{0xf8, 0x01, 0xc0}, // long list form is forbidden for payloads shorter than 56 bytes
		{0xb9, 0x00, 0x38}, // length-of-length must not have a leading zero
	}
	for _, raw := range cases {
		if _, _, err := decodeRLP(raw); err == nil {
			t.Fatalf("decodeRLP(%x) unexpectedly succeeded", raw)
		}
	}
}

func FuzzDecodeAndRecoverNeverPanics(f *testing.F) {
	keyBytes := make([]byte, 32)
	keyBytes[31] = 9
	valid := signedType2Fixture(&testing.T{}, secp256k1.PrivKeyFromBytes(keyBytes), big.NewInt(1337), nil, nil)
	f.Add(valid)
	f.Add([]byte{DynamicFeeTxType, 0xc0})
	f.Add([]byte{0x80})
	f.Fuzz(func(t *testing.T, raw []byte) {
		_, _ = DecodeAndRecover(raw, big.NewInt(1337))
	})
}
