package wallet

import (
	"math"
	"path/filepath"
	"testing"

	"bitcoin-core-v3/internal/core"
)

func TestWalletSaveLoadAndAddress(t *testing.T) {
	w, e := New()
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "wallet.json")
	if e = w.Save(p); e != nil {
		t.Fatal(e)
	}
	got, e := Load(p)
	if e != nil {
		t.Fatal(e)
	}
	if got.Address != w.Address {
		t.Fatal("address mismatch")
	}
}

func TestCreateTransactionSelectsOnlyOwnedUnlockedNativeInputs(t *testing.T) {
	w, err := New()
	if err != nil { t.Fatal(err) }
	other, err := New()
	if err != nil { t.Fatal(err) }
	utxos := []core.UTXO{
		{Outpoint: core.Outpoint{TxID:"native-ok",Index:0}, Output:core.TxOutput{Value:100,Address:w.Address}},
		{Outpoint: core.Outpoint{TxID:"foreign",Index:0}, Output:core.TxOutput{Value:1000,Address:other.Address}},
		{Outpoint: core.Outpoint{TxID:"token",Index:0}, Output:core.TxOutput{Value:1000,Address:w.Address,AssetID:"token:abc"}},
		{Outpoint: core.Outpoint{TxID:"pool",Index:0}, Output:core.TxOutput{Value:1000,Address:w.Address,PoolID:"pool-a"}},
		{Outpoint: core.Outpoint{TxID:"amm",Index:0}, Output:core.TxOutput{Value:1000,Address:w.Address,AMMReservePoolID:"pool-a"}},
		{Outpoint: core.Outpoint{TxID:"lp",Index:0}, Output:core.TxOutput{Value:1000,Address:w.Address,AssetID:core.LPAssetID("pool-a"),LPTokenPoolID:"pool-a"}},
	}
	tx, err := w.CreateTransaction(utxos, other.Address, 60, 10)
	if err != nil { t.Fatal(err) }
	if len(tx.Inputs)!=1 || tx.Inputs[0].Previous.TxID!="native-ok" {
		t.Fatalf("unexpected inputs selected: %+v",tx.Inputs)
	}
	if err:=tx.Validate(map[string]core.UTXO{core.Key(utxos[0].Outpoint):utxos[0]}); err!=nil { t.Fatalf("built transaction invalid: %v",err) }
}

func TestCreateAssetTransactionSelectsOnlyOwnedUnlockedMatchingAsset(t *testing.T) {
	w, err := New()
	if err != nil { t.Fatal(err) }
	other, err := New()
	if err != nil { t.Fatal(err) }
	asset := "token:abc"
	utxos := []core.UTXO{
		{Outpoint:core.Outpoint{TxID:"matching",Index:0},Output:core.TxOutput{Value:100,Address:w.Address,AssetID:asset}},
		{Outpoint:core.Outpoint{TxID:"foreign",Index:0},Output:core.TxOutput{Value:1000,Address:other.Address,AssetID:asset}},
		{Outpoint:core.Outpoint{TxID:"wrong-asset",Index:0},Output:core.TxOutput{Value:1000,Address:w.Address,AssetID:"token:other"}},
		{Outpoint:core.Outpoint{TxID:"reserve",Index:0},Output:core.TxOutput{Value:1000,Address:w.Address,AssetID:asset,AMMReservePoolID:"pool-a"}},
	}
	tx, err := w.CreateAssetTransaction(utxos,other.Address,asset,60,10)
	if err != nil { t.Fatal(err) }
	if len(tx.Inputs)!=1 || tx.Inputs[0].Previous.TxID!="matching" {
		t.Fatalf("unexpected inputs selected: %+v",tx.Inputs)
	}
	if err:=tx.Validate(map[string]core.UTXO{core.Key(utxos[0].Outpoint):utxos[0]}); err!=nil { t.Fatalf("built asset transaction invalid: %v",err) }
}

func TestTransactionBuildersRejectAmountFeeOverflow(t *testing.T) {
	w, err := New()
	if err != nil { t.Fatal(err) }
	if _,err=w.CreateTransaction(nil,w.Address,math.MaxInt64,1); err==nil { t.Fatal("expected native amount+fee overflow rejection") }
	if _,err=w.CreateAssetTransaction(nil,w.Address,"token:abc",math.MaxInt64,1); err==nil { t.Fatal("expected asset amount+fee overflow rejection") }
}

func TestTransactionBuildersRejectInputTotalOverflowAndIgnoreNonPositiveInputs(t *testing.T) {
	w, err := New()
	if err != nil { t.Fatal(err) }
	other, err := New()
	if err != nil { t.Fatal(err) }

	utxos := []core.UTXO{
		{Outpoint: core.Outpoint{TxID:"negative",Index:0}, Output:core.TxOutput{Value:-1,Address:w.Address}},
		{Outpoint: core.Outpoint{TxID:"zero",Index:0}, Output:core.TxOutput{Value:0,Address:w.Address}},
		{Outpoint: core.Outpoint{TxID:"small",Index:0}, Output:core.TxOutput{Value:1,Address:w.Address}},
		{Outpoint: core.Outpoint{TxID:"huge",Index:0}, Output:core.TxOutput{Value:math.MaxInt64,Address:w.Address}},
	}
	if _, err := w.CreateTransaction(utxos, other.Address, math.MaxInt64, 0); err == nil {
		t.Fatal("expected native input-total overflow rejection")
	}

	assetUTXOs := []core.UTXO{
		{Outpoint: core.Outpoint{TxID:"asset-negative",Index:0}, Output:core.TxOutput{Value:-1,Address:w.Address,AssetID:"token:abc"}},
		{Outpoint: core.Outpoint{TxID:"asset-zero",Index:0}, Output:core.TxOutput{Value:0,Address:w.Address,AssetID:"token:abc"}},
		{Outpoint: core.Outpoint{TxID:"asset-small",Index:0}, Output:core.TxOutput{Value:1,Address:w.Address,AssetID:"token:abc"}},
		{Outpoint: core.Outpoint{TxID:"asset-huge",Index:0}, Output:core.TxOutput{Value:math.MaxInt64,Address:w.Address,AssetID:"token:abc"}},
	}
	if _, err := w.CreateAssetTransaction(assetUTXOs, other.Address, "token:abc", math.MaxInt64, 0); err == nil {
		t.Fatal("expected asset input-total overflow rejection")
	}
}
