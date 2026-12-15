package core

import (
	"errors"
	"math"
	"math/big"
	"sort"
)

// LPFeeEntitlement is a deterministic allocation preview for one asset's
// accrued pool fee. It is deliberately not a spendable UTXO or consensus claim.
type LPFeeEntitlement struct {
	Address string `json:"address"`
	Amount  int64  `json:"amount_base_units"`
}

// AllocateLPFeeEntitlements distributes an already-verified fee amount pro
// rata over confirmed LP balances. Integer remainder is left unallocated so
// allocations can never exceed the fee amount. The caller must supply balances
// from the canonical UTXO set, not a wallet or mempool view.
func AllocateLPFeeEntitlements(fee int64, balances map[string]int64) ([]LPFeeEntitlement, int64, error) {
	if fee < 0 {
		return nil, 0, errors.New("fee amount cannot be negative")
	}
	var supply int64
	for address, amount := range balances {
		if address == "" || amount <= 0 || supply > math.MaxInt64-amount {
			return nil, 0, errors.New("invalid LP balance or supply overflow")
		}
		supply += amount
	}
	if fee == 0 {
		return []LPFeeEntitlement{}, 0, nil
	}
	if supply == 0 {
		return nil, 0, errors.New("cannot allocate fees without LP supply")
	}
	addresses := make([]string, 0, len(balances))
	for address := range balances {
		addresses = append(addresses, address)
	}
	sort.Strings(addresses)
	out := make([]LPFeeEntitlement, 0, len(addresses))
	var allocated int64
	for _, address := range addresses {
		n := new(big.Int).Mul(big.NewInt(fee), big.NewInt(balances[address]))
		n.Quo(n, big.NewInt(supply))
		if !n.IsInt64() || n.Int64() < 0 || allocated > fee-n.Int64() {
			return nil, 0, errors.New("LP fee allocation overflow")
		}
		amount := n.Int64()
		if amount > 0 {
			out = append(out, LPFeeEntitlement{Address: address, Amount: amount})
		}
		allocated += amount
	}
	return out, fee - allocated, nil
}

// LPFeeBalances derives confirmed share balances from canonical chain UTXOs.
func (c *Chain) LPFeeBalances(poolID string) (map[string]int64, error) {
	if _, ok := c.AMMPools[poolID]; !ok {
		return nil, errors.New("AMM pool is not registered")
	}
	return lpFeeBalancesFromUTXOs(poolID, c.UTXOs)
}

// AMMFeeClaimable returns consensus-tracked spendable fee credit for an LP owner.
func (c *Chain) AMMFeeClaimable(poolID, assetID, address string) int64 {
	if c == nil || address == "" {
		return 0
	}
	return c.AMMFeeClaims[ammFeeClaimKey(poolID, assetID, address)]
}

// PreviewLPFeeEntitlements allocates a caller-supplied, independently verified
// fee amount against canonical LP balances. It does not prove that the fee was
// accrued on-chain and does not authorize a claim transaction.
func (c *Chain) PreviewLPFeeEntitlements(poolID string, fee int64) ([]LPFeeEntitlement, int64, error) {
	balances, err := c.LPFeeBalances(poolID)
	if err != nil {
		return nil, 0, err
	}
	return AllocateLPFeeEntitlements(fee, balances)
}

// accrueAMMFeeClaims distributes newly accrued fees plus prior integer dust.
// Dust remains a pool liability and is carried until a later swap can allocate
// it; no amount is silently discarded by per-owner integer division.
func accrueAMMFeeClaims(claims, remainders map[string]int64, poolID, assetID string, fee int64, balances map[string]int64) error {
	if fee < 0 {
		return errors.New("fee amount cannot be negative")
	}
	key := poolID + "|" + assetID
	prior := remainders[key]
	if prior < 0 || prior > math.MaxInt64-fee {
		return errors.New("fee remainder overflow or invalid remainder")
	}
	distributable := fee + prior
	if distributable == 0 || len(balances) == 0 {
		return nil
	}
	allocations, dust, err := AllocateLPFeeEntitlements(distributable, balances)
	if err != nil {
		return err
	}
	for _, a := range allocations {
		claimKey := ammFeeClaimKey(poolID, assetID, a.Address)
		if claims[claimKey] < 0 || claims[claimKey] > math.MaxInt64-a.Amount {
			return errors.New("LP fee claim balance overflow")
		}
		claims[claimKey] += a.Amount
	}
	remainders[key] = dust
	return nil
}
