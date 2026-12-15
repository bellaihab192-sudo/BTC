// Package amm provides deterministic constant-product quote calculations.
// It does not custody assets, mutate chain state, or execute swaps.
package amm

import (
	"errors"
	"math/big"
)

const FeeDenominator int64 = 10_000

type Pool struct {
	ID          string `json:"pool_id"`
	Asset0      string `json:"asset0"`
	Asset1      string `json:"asset1"`
	Reserve0    int64  `json:"reserve0_base_units"`
	Reserve1    int64  `json:"reserve1_base_units"`
	FeeBPS      int64  `json:"fee_bps"`
	StateSource string `json:"state_source"`
}

type Quote struct {
	PoolID             string `json:"pool_id"`
	AssetIn            string `json:"asset_in"`
	AssetOut           string `json:"asset_out"`
	AmountIn           int64  `json:"amount_in_base_units"`
	AmountOut          int64  `json:"amount_out_base_units"`
	MinimumAmountOut   int64  `json:"minimum_amount_out_base_units"`
	FeeBPS             int64  `json:"fee_bps"`
	FeeAmount          int64  `json:"fee_amount_base_units"`
	SlippageBPS        int64  `json:"slippage_bps"`
	ExecutionAvailable bool   `json:"execution_available"`
}

// QuoteExactIn calculates floor((amountIn*(1-fee))*reserveOut /
// (reserveIn*denominator + amountIn*(1-fee))). Big integers prevent overflow.
// Slippage protection is a caller-supplied minimum-out calculation only.
func QuoteExactIn(pool Pool, assetIn string, amountIn, slippageBPS int64) (Quote, error) {
	if pool.ID == "" || pool.Asset0 == "" || pool.Asset1 == "" || pool.Asset0 == pool.Asset1 {
		return Quote{}, errors.New("pool id and two distinct asset ids are required")
	}
	if pool.Reserve0 <= 0 || pool.Reserve1 <= 0 {
		return Quote{}, errors.New("both pool reserves must be positive")
	}
	if pool.FeeBPS < 0 || pool.FeeBPS >= FeeDenominator {
		return Quote{}, errors.New("fee must be between 0 and 9999 basis points")
	}
	if amountIn <= 0 {
		return Quote{}, errors.New("amount in must be positive")
	}
	if slippageBPS < 0 || slippageBPS > FeeDenominator {
		return Quote{}, errors.New("slippage must be between 0 and 10000 basis points")
	}

	var reserveIn, reserveOut int64
	var assetOut string
	switch assetIn {
	case pool.Asset0:
		reserveIn, reserveOut, assetOut = pool.Reserve0, pool.Reserve1, pool.Asset1
	case pool.Asset1:
		reserveIn, reserveOut, assetOut = pool.Reserve1, pool.Reserve0, pool.Asset0
	default:
		return Quote{}, errors.New("input asset is not in this pool")
	}

	denom := big.NewInt(FeeDenominator)
	amount := big.NewInt(amountIn)
	feeFactor := big.NewInt(FeeDenominator - pool.FeeBPS)
	effectiveNumerator := new(big.Int).Mul(amount, feeFactor)
	effective := new(big.Int).Quo(new(big.Int).Set(effectiveNumerator), denom)
	if effective.Sign() == 0 {
		return Quote{}, errors.New("input amount is too small after fee")
	}

	numerator := new(big.Int).Mul(effectiveNumerator, big.NewInt(reserveOut))
	denominator := new(big.Int).Mul(big.NewInt(reserveIn), denom)
	denominator.Add(denominator, effectiveNumerator)
	out := new(big.Int).Quo(numerator, denominator)
	if !out.IsInt64() || out.Sign() <= 0 || out.Cmp(big.NewInt(reserveOut)) >= 0 {
		return Quote{}, errors.New("quoted output is zero or outside reserve bounds")
	}

	fee := new(big.Int).Sub(amount, effective)
	minimum := new(big.Int).Mul(out, big.NewInt(FeeDenominator-slippageBPS))
	minimum.Quo(minimum, denom)
	if !fee.IsInt64() || !minimum.IsInt64() {
		return Quote{}, errors.New("quote result overflow")
	}
	return Quote{PoolID: pool.ID, AssetIn: assetIn, AssetOut: assetOut, AmountIn: amountIn,
		AmountOut: out.Int64(), MinimumAmountOut: minimum.Int64(), FeeBPS: pool.FeeBPS,
		FeeAmount: fee.Int64(), SlippageBPS: slippageBPS, ExecutionAvailable: false}, nil
}
