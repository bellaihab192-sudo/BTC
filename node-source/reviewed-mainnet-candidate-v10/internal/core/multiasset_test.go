package core

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
)

func TestMultiAssetConservationIsPerAsset(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	owner := Address(pub)
	asset := "token:usd-test"
	outpoint := Outpoint{TxID: "asset-seed", Index: 0}
	utxos := map[string]UTXO{Key(outpoint): {Outpoint: outpoint, Output: TxOutput{Value: 1000, Address: owner, AssetID: asset}}}

	good := Transaction{Inputs: []TxInput{{Previous: outpoint}}, Outputs: []TxOutput{{Value: 700, Address: "btcreceiver", AssetID: asset}, {Value: 300, Address: owner, AssetID: asset}}}
	if err := SignInput(&good, 0, priv); err != nil {
		t.Fatal(err)
	}
	good.RefreshID()
	if err := good.Validate(utxos); err != nil {
		t.Fatalf("valid same-asset spend rejected: %v", err)
	}

	crossAsset := Transaction{Inputs: []TxInput{{Previous: outpoint}}, Outputs: []TxOutput{{Value: 1000, Address: "btcreceiver"}}}
	if err := SignInput(&crossAsset, 0, priv); err != nil {
		t.Fatal(err)
	}
	crossAsset.RefreshID()
	if err := crossAsset.Validate(utxos); err == nil {
		t.Fatal("non-native asset was converted into native BTC")
	}

	overdraw := Transaction{Inputs: []TxInput{{Previous: outpoint}}, Outputs: []TxOutput{{Value: 1001, Address: "btcreceiver", AssetID: asset}}}
	if err := SignInput(&overdraw, 0, priv); err != nil {
		t.Fatal(err)
	}
	overdraw.RefreshID()
	if err := overdawValidate(overdraw, utxos); err == nil {
		t.Fatal("asset inflation accepted")
	}
}

func overdawValidate(tx Transaction, utxos map[string]UTXO) error { return tx.Validate(utxos) }

func TestLegacyOutputResolvesToNativeBTC(t *testing.T) {
	if got := (TxOutput{Value: 1, Address: "btcowner"}).OutputAssetID(); got != AssetID {
		t.Fatalf("legacy asset=%q", got)
	}
	if !validAssetID("btc:native") || !validAssetID("token:usd-test") || validAssetID("TOKEN USD") {
		t.Fatal("asset identifier validation mismatch")
	}
}

func TestNativeBalanceDoesNotIncludeOtherAssets(t *testing.T) {
	c := NewGenesis(1)
	c.UTXOs["native:0"] = UTXO{Outpoint: Outpoint{TxID: "native", Index: 0}, Output: TxOutput{Value: 500, Address: "btcowner"}}
	c.UTXOs["token:0"] = UTXO{Outpoint: Outpoint{TxID: "token", Index: 0}, Output: TxOutput{Value: 900, Address: "btcowner", AssetID: "token:usd"}}
	if got := c.Balance("btcowner"); got != 500 {
		t.Fatalf("BTC balance=%d, want 500", got)
	}
	if got := c.AssetBalance("btcowner", "token:usd"); got != 900 {
		t.Fatalf("token balance=%d, want 900", got)
	}
}
