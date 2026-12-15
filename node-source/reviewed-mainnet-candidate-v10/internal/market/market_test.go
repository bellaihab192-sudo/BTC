package market

import (
	"bitcoin-core-v3/internal/core"
	"testing"
)

func TestSummaryNeverFabricatesPrice(t *testing.T) {
	c := core.NewGenesis(8)
	_, err := c.Mine("btcminer", nil)
	if err != nil {
		t.Fatal(err)
	}
	s := Build(c)
	if s.Issued != core.GenesisReserve+core.InitialReward || s.Price != nil {
		t.Fatalf("unexpected market summary: %+v", s)
	}
	if s.HolderCount != 2 || s.UTXOCount != 2 {
		t.Fatalf("unexpected holder state: %+v", s)
	}
}

func TestNativeMarketMetricsExcludeOtherAssets(t *testing.T) {
	c := core.NewGenesis(1)
	c.UTXOs["btc:0"] = core.UTXO{Outpoint: core.Outpoint{TxID: "btc", Index: 0}, Output: core.TxOutput{Value: 500, Address: "btcowner"}}
	c.UTXOs["token:0"] = core.UTXO{Outpoint: core.Outpoint{TxID: "token", Index: 0}, Output: core.TxOutput{Value: 900, Address: "btcowner", AssetID: "token:usd"}}
	s := Build(c)
	if s.UTXOCount != 2 || s.HolderCount != 2 {
		t.Fatalf("non-native UTXO leaked into BTC market summary: %+v", s)
	}
	h := Holders(c, 10)
	if len(h) != 2 {
		t.Fatalf("non-native balance leaked into BTC holders: %+v", h)
	}
}
