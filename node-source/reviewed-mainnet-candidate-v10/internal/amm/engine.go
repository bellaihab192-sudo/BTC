package amm

import (
	"errors"
	"math/big"
	"sync"
)

// Engine is a deterministic in-memory AMM state machine for development and
// conformance testing. It is NOT connected to block consensus or persisted UTXOs.
type Engine struct {
	mu    sync.RWMutex
	pools map[string]*EnginePool
}

type EnginePool struct {
	ID          string           `json:"pool_id"`
	Asset0      string           `json:"asset0"`
	Asset1      string           `json:"asset1"`
	Reserve0    int64            `json:"reserve0_base_units"`
	Reserve1    int64            `json:"reserve1_base_units"`
	TotalShares int64            `json:"total_lp_shares"`
	FeeBPS      int64            `json:"fee_bps"`
	LPBalances  map[string]int64 `json:"lp_balances"`
}

type LiquidityResult struct {
	PoolID  string `json:"pool_id"`
	Shares  int64  `json:"shares_minted"`
	Amount0 int64  `json:"amount0_used"`
	Amount1 int64  `json:"amount1_used"`
}

type SwapResult struct {
	PoolID    string `json:"pool_id"`
	AssetIn   string `json:"asset_in"`
	AssetOut  string `json:"asset_out"`
	AmountIn  int64  `json:"amount_in"`
	AmountOut int64  `json:"amount_out"`
	FeeAmount int64  `json:"fee_amount"`
}

func NewEngine() *Engine { return &Engine{pools: make(map[string]*EnginePool)} }

func clonePool(p *EnginePool) EnginePool {
	c := *p
	c.LPBalances = make(map[string]int64, len(p.LPBalances))
	for k, v := range p.LPBalances {
		c.LPBalances[k] = v
	}
	return c
}

func (e *Engine) Snapshot(poolID string) (EnginePool, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	p, ok := e.pools[poolID]
	if !ok {
		return EnginePool{}, false
	}
	return clonePool(p), true
}

func (e *Engine) AddLiquidity(poolID, asset0, asset1, provider string, amount0, amount1, feeBPS, minShares int64) (LiquidityResult, error) {
	if poolID == "" || asset0 == "" || asset1 == "" || asset0 == asset1 || provider == "" {
		return LiquidityResult{}, errors.New("pool, distinct assets, and provider are required")
	}
	if amount0 <= 0 || amount1 <= 0 || feeBPS < 0 || feeBPS >= FeeDenominator || minShares < 0 {
		return LiquidityResult{}, errors.New("invalid liquidity amounts, fee, or minimum shares")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	p, exists := e.pools[poolID]
	if !exists {
		shares := new(big.Int).Mul(big.NewInt(amount0), big.NewInt(amount1))
		shares.Sqrt(shares)
		if !shares.IsInt64() || shares.Sign() <= 0 || shares.Int64() < minShares {
			return LiquidityResult{}, errors.New("initial LP shares below minimum or overflow")
		}
		p = &EnginePool{ID: poolID, Asset0: asset0, Asset1: asset1, FeeBPS: feeBPS, TotalShares: shares.Int64(), LPBalances: map[string]int64{provider: shares.Int64()}}
		p.Reserve0, p.Reserve1 = amount0, amount1
		e.pools[poolID] = p
		return LiquidityResult{PoolID: poolID, Shares: shares.Int64(), Amount0: amount0, Amount1: amount1}, nil
	}
	if p.Asset0 != asset0 || p.Asset1 != asset1 || p.FeeBPS != feeBPS {
		return LiquidityResult{}, errors.New("pool asset order or fee mismatch")
	}
	// Require exact proportional deposits; no silent donation of excess assets.
	left := new(big.Int).Mul(big.NewInt(amount0), big.NewInt(p.Reserve1))
	right := new(big.Int).Mul(big.NewInt(amount1), big.NewInt(p.Reserve0))
	if left.Cmp(right) != 0 {
		return LiquidityResult{}, errors.New("deposit must match current pool ratio")
	}
	shares := new(big.Int).Quo(new(big.Int).Mul(big.NewInt(amount0), big.NewInt(p.TotalShares)), big.NewInt(p.Reserve0))
	if !shares.IsInt64() || shares.Sign() <= 0 || shares.Int64() < minShares || p.TotalShares > int64(^uint64(0)>>1)-shares.Int64() || p.LPBalances[provider] > int64(^uint64(0)>>1)-shares.Int64() || p.Reserve0 > int64(^uint64(0)>>1)-amount0 || p.Reserve1 > int64(^uint64(0)>>1)-amount1 {
		return LiquidityResult{}, errors.New("LP share minimum, precision, or reserve overflow")
	}
	p.Reserve0 += amount0
	p.Reserve1 += amount1
	p.TotalShares += shares.Int64()
	p.LPBalances[provider] += shares.Int64()
	return LiquidityResult{PoolID: poolID, Shares: shares.Int64(), Amount0: amount0, Amount1: amount1}, nil
}

func (e *Engine) RemoveLiquidity(poolID, provider string, shares, min0, min1 int64) (LiquidityResult, error) {
	if shares <= 0 || min0 < 0 || min1 < 0 || provider == "" {
		return LiquidityResult{}, errors.New("invalid LP withdrawal")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	p, ok := e.pools[poolID]
	if !ok {
		return LiquidityResult{}, errors.New("unknown pool")
	}
	owned := p.LPBalances[provider]
	if shares > owned || shares > p.TotalShares {
		return LiquidityResult{}, errors.New("insufficient LP shares")
	}
	a0 := new(big.Int).Quo(new(big.Int).Mul(big.NewInt(p.Reserve0), big.NewInt(shares)), big.NewInt(p.TotalShares))
	a1 := new(big.Int).Quo(new(big.Int).Mul(big.NewInt(p.Reserve1), big.NewInt(shares)), big.NewInt(p.TotalShares))
	if !a0.IsInt64() || !a1.IsInt64() || a0.Int64() < min0 || a1.Int64() < min1 || a0.Sign() <= 0 || a1.Sign() <= 0 {
		return LiquidityResult{}, errors.New("withdrawal below minimum or precision")
	}
	p.Reserve0 -= a0.Int64()
	p.Reserve1 -= a1.Int64()
	p.TotalShares -= shares
	p.LPBalances[provider] -= shares
	if p.LPBalances[provider] == 0 {
		delete(p.LPBalances, provider)
	}
	return LiquidityResult{PoolID: poolID, Shares: -shares, Amount0: a0.Int64(), Amount1: a1.Int64()}, nil
}

// TransferShares moves LP ownership without changing reserves or total supply.
// It is an engine-level operation only; it is not yet a consensus transaction.
func (e *Engine) TransferShares(poolID, from, to string, shares int64) error {
	if poolID == "" || from == "" || to == "" || from == to || shares <= 0 {
		return errors.New("invalid LP share transfer")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	p, ok := e.pools[poolID]
	if !ok {
		return errors.New("unknown pool")
	}
	if p.LPBalances[from] < shares {
		return errors.New("insufficient LP shares")
	}
	if p.LPBalances[to] > int64(^uint64(0)>>1)-shares {
		return errors.New("recipient LP balance overflow")
	}
	p.LPBalances[from] -= shares
	if p.LPBalances[from] == 0 {
		delete(p.LPBalances, from)
	}
	p.LPBalances[to] += shares
	return nil
}

// Audit checks the engine's local accounting invariant: all holder balances
// must be positive and their sum must equal the pool's total LP share supply.
func (e *Engine) Audit(poolID string) error {
	e.mu.RLock()
	defer e.mu.RUnlock()
	p, ok := e.pools[poolID]
	if !ok {
		return errors.New("unknown pool")
	}
	if p.Reserve0 <= 0 || p.Reserve1 <= 0 || p.TotalShares <= 0 {
		return errors.New("pool reserves and share supply must be positive")
	}
	var total int64
	for holder, balance := range p.LPBalances {
		if holder == "" || balance <= 0 || total > int64(^uint64(0)>>1)-balance {
			return errors.New("invalid LP holder balance or supply overflow")
		}
		total += balance
	}
	if total != p.TotalShares {
		return errors.New("LP holder balances do not equal total share supply")
	}
	return nil
}

func (e *Engine) SwapExactIn(poolID, trader, assetIn string, amountIn, minOut int64) (SwapResult, error) {
	if trader == "" || amountIn <= 0 || minOut < 0 {
		return SwapResult{}, errors.New("invalid swap request")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	p, ok := e.pools[poolID]
	if !ok {
		return SwapResult{}, errors.New("unknown pool")
	}
	var rin, rout *int64
	assetOut := ""
	if assetIn == p.Asset0 {
		rin, rout, assetOut = &p.Reserve0, &p.Reserve1, p.Asset1
	} else if assetIn == p.Asset1 {
		rin, rout, assetOut = &p.Reserve1, &p.Reserve0, p.Asset0
	} else {
		return SwapResult{}, errors.New("input asset is not in pool")
	}
	feeFactor := big.NewInt(FeeDenominator - p.FeeBPS)
	effectiveNumerator := new(big.Int).Mul(big.NewInt(amountIn), feeFactor)
	numerator := new(big.Int).Mul(effectiveNumerator, big.NewInt(*rout))
	denominator := new(big.Int).Mul(big.NewInt(*rin), big.NewInt(FeeDenominator))
	denominator.Add(denominator, effectiveNumerator)
	out := numerator.Quo(numerator, denominator)
	fee := new(big.Int).Sub(big.NewInt(amountIn), new(big.Int).Quo(new(big.Int).Set(effectiveNumerator), big.NewInt(FeeDenominator)))
	if !out.IsInt64() || !fee.IsInt64() || out.Sign() <= 0 || out.Int64() < minOut || out.Int64() >= *rout || *rin > int64(^uint64(0)>>1)-amountIn {
		return SwapResult{}, errors.New("swap output below minimum, reserve bound, or overflow")
	}
	*rin += amountIn
	*rout -= out.Int64()
	return SwapResult{PoolID: poolID, AssetIn: assetIn, AssetOut: assetOut, AmountIn: amountIn, AmountOut: out.Int64(), FeeAmount: fee.Int64()}, nil
}
