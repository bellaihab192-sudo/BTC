// Package market builds exchange-readable market data from validated chain state.
// It deliberately never invents a price or liquidity reserve.
package market

import (
	"bitcoin-core-v3/internal/core"
	"sort"
)

type Summary struct {
	ChainID          string           `json:"chain_id"`
	AssetID          string           `json:"asset_id"`
	Symbol           string           `json:"symbol"`
	Decimals         int              `json:"decimals"`
	Height           uint64           `json:"height"`
	TipHash          string           `json:"tip_hash"`
	Issued           int64            `json:"issued_base_units"`
	MaxSupply        int64            `json:"max_supply_base_units"`
	Circulating      int64            `json:"circulating_base_units"`
	UTXOCount        int              `json:"utxo_count"`
	HolderCount      int              `json:"holder_count"`
	TransactionCount uint64           `json:"transaction_count"`
	TransferVolume   int64            `json:"observed_output_volume_base_units"`
	Price            *float64         `json:"price_usd"`
	PriceStatus      string           `json:"price_status"`
	LiquidityStatus  string           `json:"liquidity_status"`
	NativeLiquidity  int64            `json:"native_liquidity_reserve_base_units"`
	LiquidityPools   map[string]int64 `json:"native_liquidity_pools_base_units"`
}

type Holder struct {
	Address string `json:"address"`
	Balance int64  `json:"balance_base_units"`
}

// Build derives all balances from the current validated UTXO set. The USD price
// remains nil until a real, verified market exists; supply is not a price oracle.
func Build(c *core.Chain) Summary {
	balances := map[string]int64{}
	nativeUTXOs := 0
	for _, u := range c.UTXOs {
		if u.Output.OutputAssetID() != core.AssetID {
			continue
		}
		balances[u.Output.Address] += u.Output.Value
		nativeUTXOs++
	}
	var txCount uint64
	var volume int64
	for _, b := range c.Blocks {
		txCount += uint64(len(b.Transactions))
		for i, tx := range b.Transactions {
			if i == 0 {
				continue
			} // exclude coinbase issuance
			for _, out := range tx.Outputs {
				if out.OutputAssetID() == core.AssetID {
					volume += out.Value
				}
			}
		}
	}
	var tip string
	var height uint64
	if len(c.Blocks) > 0 {
		tip = c.Blocks[len(c.Blocks)-1].Hash
		height = c.Blocks[len(c.Blocks)-1].Height
	}
	reserves := c.LiquidityReserves()
	var totalReserve int64
	for _, amount := range reserves {
		totalReserve += amount
	}
	status := "no_funded_native_reserves"
	if totalReserve > 0 {
		status = "funded_on_chain_native_reserves"
	}
	return Summary{ChainID: core.NetworkID, AssetID: core.AssetID, Symbol: core.Symbol, Decimals: 8,
		Height: height, TipHash: tip, Issued: c.Issued, MaxSupply: core.MaxSupply, Circulating: c.Issued,
		UTXOCount: nativeUTXOs, HolderCount: len(balances), TransactionCount: txCount,
		TransferVolume: volume, Price: nil, PriceStatus: "unavailable_no_verified_market", LiquidityStatus: status, NativeLiquidity: totalReserve, LiquidityPools: reserves}
}
func Holders(c *core.Chain, limit int) []Holder {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	balances := map[string]int64{}
	for _, u := range c.UTXOs {
		if u.Output.OutputAssetID() == core.AssetID {
			balances[u.Output.Address] += u.Output.Value
		}
	}
	out := make([]Holder, 0, len(balances))
	for a, b := range balances {
		if b > 0 {
			out = append(out, Holder{a, b})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Balance > out[j].Balance })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
