package main

import (
	"testing"

	"bitcoin-core-v3/internal/core"
)

func TestWalletSpendableUTXOsExcludeImmatureAndLockedOutputs(t *testing.T) {
	utxos := []core.UTXO{
		{Outpoint: core.Outpoint{TxID: "immature", Index: 0}, Output: core.TxOutput{Value: 10, Address: "btc-owner"}, Coinbase: true, Height: 50},
		{Outpoint: core.Outpoint{TxID: "mature", Index: 0}, Output: core.TxOutput{Value: 20, Address: "btc-owner"}, Coinbase: true, Height: 1},
		{Outpoint: core.Outpoint{TxID: "ordinary", Index: 0}, Output: core.TxOutput{Value: 30, Address: "btc-owner"}},
		{Outpoint: core.Outpoint{TxID: "pool", Index: 0}, Output: core.TxOutput{Value: 40, Address: "btc-owner", PoolID: "pool-1"}},
		{Outpoint: core.Outpoint{TxID: "amm", Index: 0}, Output: core.TxOutput{Value: 50, Address: "btc-owner", AMMReservePoolID: "amm-1"}},
		{Outpoint: core.Outpoint{TxID: "lp", Index: 0}, Output: core.TxOutput{Value: 60, Address: "btc-owner", LPTokenPoolID: "amm-1"}},
		{Outpoint: core.Outpoint{TxID: "reserved", Index: 0}, Output: core.TxOutput{Value: 70, Address: "btc-owner"}},
	}
	reserved := map[string]bool{core.Key(utxos[6].Outpoint): true}
	got, total := walletSpendableUTXOs(utxos, reserved, 101)
	if len(got) != 2 || total != 50 {
		t.Fatalf("got %d spendable UTXOs totaling %d; want 2 totaling 50", len(got), total)
	}
	if got[0].Outpoint.TxID != "mature" || got[1].Outpoint.TxID != "ordinary" {
		t.Fatalf("unexpected spendable UTXOs: %+v", got)
	}
}

func TestWalletSpendableUTXOsRejectFutureCoinbaseHeight(t *testing.T) {
	u := core.UTXO{Outpoint: core.Outpoint{TxID: "future", Index: 0}, Output: core.TxOutput{Value: 1, Address: "btc-owner"}, Coinbase: true, Height: 200}
	got, total := walletSpendableUTXOs([]core.UTXO{u}, nil, 100)
	if len(got) != 0 || total != 0 {
		t.Fatalf("future coinbase output incorrectly spendable: %+v total=%d", got, total)
	}
}
