package core

import (
	"errors"
	"math"
	"sort"
)

// AMMPoolAudit is a deterministic read-only view of canonical pool custody,
// LP ownership and fee liabilities. It does not grant spending authority.
type AMMPoolAudit struct {
	PoolID        string           `json:"pool_id"`
	Asset0        string           `json:"asset0"`
	Asset1        string           `json:"asset1"`
	Reserve0      int64            `json:"reserve0"`
	Reserve1      int64            `json:"reserve1"`
	LPSupply      int64            `json:"lp_supply"`
	LPBalances    map[string]int64 `json:"lp_balances"`
	ReserveOwners []string         `json:"reserve_owners"`
	FeeAccrued0   int64            `json:"fee_accrued_asset0"`
	FeeAccrued1   int64            `json:"fee_accrued_asset1"`
	FeeClaimable0 int64            `json:"fee_claimable_asset0"`
	FeeClaimable1 int64            `json:"fee_claimable_asset1"`
	FeeRemainder0 int64            `json:"fee_remainder_asset0"`
	FeeRemainder1 int64            `json:"fee_remainder_asset1"`
	CustodyMode   string           `json:"custody_mode"`
	Warnings      []string         `json:"warnings"`
}

// AuditAMMPool derives an audit report exclusively from canonical chain state.
// Custody is currently classified as single-owner or multi-owner; the latter
// is reported for visibility, not represented as threshold/multisig security.
func (c *Chain) AuditAMMPool(poolID string) (AMMPoolAudit, error) {
	if c == nil {
		return AMMPoolAudit{}, errors.New("nil chain")
	}
	pool, ok := c.AMMPools[poolID]
	if !ok {
		return AMMPoolAudit{}, errors.New("AMM pool is not registered")
	}
	a := AMMPoolAudit{PoolID: poolID, Asset0: pool.Asset0, Asset1: pool.Asset1, LPBalances: map[string]int64{}, Warnings: []string{}}
	owners := map[string]bool{}
	for _, u := range c.UTXOs {
		o := u.Output
		if o.AMMReservePoolID == poolID {
			asset := o.OutputAssetID()
			if asset != pool.Asset0 && asset != pool.Asset1 {
				return AMMPoolAudit{}, errors.New("pool has reserve UTXO outside registered pair")
			}
			if o.Value <= 0 {
				return AMMPoolAudit{}, errors.New("pool has non-positive reserve UTXO")
			}
			if asset == pool.Asset0 {
				if a.Reserve0 > math.MaxInt64-o.Value {
					return AMMPoolAudit{}, errors.New("reserve0 overflow")
				}
				a.Reserve0 += o.Value
			} else {
				if a.Reserve1 > math.MaxInt64-o.Value {
					return AMMPoolAudit{}, errors.New("reserve1 overflow")
				}
				a.Reserve1 += o.Value
			}
			owners[o.Address] = true
		}
		if o.LPTokenPoolID == poolID {
			if o.OutputAssetID() != LPAssetID(poolID) || o.Value <= 0 {
				return AMMPoolAudit{}, errors.New("invalid LP token UTXO")
			}
			if a.LPBalances[o.Address] > math.MaxInt64-o.Value || a.LPSupply > math.MaxInt64-o.Value {
				return AMMPoolAudit{}, errors.New("LP supply overflow")
			}
			a.LPBalances[o.Address] += o.Value
			a.LPSupply += o.Value
		}
	}
	for owner := range owners {
		a.ReserveOwners = append(a.ReserveOwners, owner)
	}
	sort.Strings(a.ReserveOwners)
	sort.Strings(a.Warnings)
	if len(owners) == 0 {
		a.CustodyMode = "unfunded"
		a.Warnings = append(a.Warnings, "pool has no reserve UTXOs")
	} else if len(owners) == 1 {
		a.CustodyMode = "single-owner"
		a.Warnings = append(a.Warnings, "reserve custody is controlled by one address; this is not decentralized custody")
	} else {
		a.CustodyMode = "multiple-addresses"
		a.Warnings = append(a.Warnings, "multiple reserve addresses do not by themselves provide threshold or multisignature protection")
	}
	k0, k1 := poolID+"|"+pool.Asset0, poolID+"|"+pool.Asset1
	a.FeeAccrued0, a.FeeAccrued1 = c.AMMFeeAccrued[k0], c.AMMFeeAccrued[k1]
	a.FeeRemainder0, a.FeeRemainder1 = c.AMMFeeRemainder[k0], c.AMMFeeRemainder[k1]
	for k, v := range c.AMMFeeClaims {
		if v < 0 {
			return AMMPoolAudit{}, errors.New("negative AMM fee claim balance")
		}
		prefix0, prefix1 := poolID+"|"+pool.Asset0+"|", poolID+"|"+pool.Asset1+"|"
		if len(k) > len(prefix0) && k[:len(prefix0)] == prefix0 {
			if a.FeeClaimable0 > math.MaxInt64-v {
				return AMMPoolAudit{}, errors.New("fee claim total overflow")
			}
			a.FeeClaimable0 += v
		}
		if len(k) > len(prefix1) && k[:len(prefix1)] == prefix1 {
			if a.FeeClaimable1 > math.MaxInt64-v {
				return AMMPoolAudit{}, errors.New("fee claim total overflow")
			}
			a.FeeClaimable1 += v
		}
	}
	if a.FeeAccrued0 < 0 || a.FeeAccrued1 < 0 || a.FeeRemainder0 < 0 || a.FeeRemainder1 < 0 {
		return AMMPoolAudit{}, errors.New("negative AMM fee accounting state")
	}
	return a, nil
}

// AuditAMMPools returns reports in stable pool-ID order for monitoring and
// release checks. Each report is derived from the same canonical snapshot.
func (c *Chain) AuditAMMPools() ([]AMMPoolAudit, error) {
	if c == nil {
		return nil, errors.New("nil chain")
	}
	ids := make([]string, 0, len(c.AMMPools))
	for id := range c.AMMPools {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]AMMPoolAudit, 0, len(ids))
	for _, id := range ids {
		a, err := c.AuditAMMPool(id)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}
