package core

import (
	"crypto/ed25519"
	"encoding/hex"
	"testing"
)

// TestV31Ed25519GoldenVector pins the exact address derivation, JSON signing
// preimage, Ed25519 signature, and transaction ID consumed by V31 consensus.
// Mobile clients must reproduce these bytes exactly before signing is enabled.
func TestV31Ed25519GoldenVector(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey := privateKey.Public().(ed25519.PublicKey)

	const wantPublicKey = "03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8"
	const wantAddress = "btc56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c"
	if got := hex.EncodeToString(publicKey); got != wantPublicKey {
		t.Fatalf("public key mismatch: got %s", got)
	}
	if got := Address(publicKey); got != wantAddress {
		t.Fatalf("address mismatch: got %s", got)
	}

	tx := Transaction{
		Inputs: []TxInput{{
			Previous: Outpoint{
				TxID:  "1111111111111111111111111111111111111111111111111111111111111111",
				Index: 1,
			},
		}},
		Outputs: []TxOutput{{Value: 123456789, Address: wantAddress}},
	}
	if err := SignInput(&tx, 0, privateKey); err != nil {
		t.Fatal(err)
	}
	const wantSignature = "c7c187907c37b641f6989f3367ec8e3e7b3c7b6bc72cd84bcd0bddbdf8d6ee5b829f0ac8987ac0ddd589611a5e2ebdaea53ec0aebd99cc9510a9bf89306dd609"
	if tx.Inputs[0].Signature != wantSignature {
		t.Fatalf("signature mismatch: got %s", tx.Inputs[0].Signature)
	}
	const wantTxID = "ad42dc26ab9753054e3cb4ede0cd17075ea17e165cc9f1ee699d1ef5d3d6b89c"
	if tx.ID != wantTxID {
		t.Fatalf("transaction ID mismatch: got %s", tx.ID)
	}
	sig, err := hex.DecodeString(tx.Inputs[0].Signature)
	if err != nil {
		t.Fatal(err)
	}
	if !ed25519.Verify(publicKey, tx.signingBytes(0), sig) {
		t.Fatal("golden signature did not verify")
	}
}
