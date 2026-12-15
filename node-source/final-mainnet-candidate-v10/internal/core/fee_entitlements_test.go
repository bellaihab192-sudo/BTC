package core

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
)

func TestAllocateLPFeeEntitlementsProRataAndDust(t *testing.T) {
	got, dust, err := AllocateLPFeeEntitlements(10, map[string]int64{"btcB": 1, "btcA": 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Address != "btcA" || got[0].Amount != 6 || got[1].Address != "btcB" || got[1].Amount != 3 || dust != 1 {
		t.Fatalf("unexpected allocation: %#v dust=%d", got, dust)
	}
}

func TestAllocateLPFeeEntitlementsRejectsInvalidSupply(t *testing.T) {
	if _, _, err := AllocateLPFeeEntitlements(1, nil); err == nil {
		t.Fatal("expected empty supply rejection")
	}
	if _, _, err := AllocateLPFeeEntitlements(1, map[string]int64{"x": -1}); err == nil {
		t.Fatal("expected negative balance rejection")
	}
	if _, _, err := AllocateLPFeeEntitlements(-1, map[string]int64{"x": 1}); err == nil {
		t.Fatal("expected negative fee rejection")
	}
}

func TestLPFeeBalancesUsesCanonicalTaggedUTXOs(t *testing.T) {
	c := NewGenesis(1)
	pool := AMMPoolRegistration{ID: "fee-pool", Asset0: AssetID, Asset1: "token:usd", FeeBPS: 30}
	c.AMMPools[pool.ID] = pool
	p := Outpoint{TxID: "lp1", Index: 0}
	c.UTXOs[Key(p)] = UTXO{Outpoint: p, Output: TxOutput{Value: 7, Address: "btc-holder", AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID}}
	balances, err := c.LPFeeBalances(pool.ID)
	if err != nil {
		t.Fatal(err)
	}
	if balances["btc-holder"] != 7 {
		t.Fatalf("unexpected balances: %#v", balances)
	}
}

func TestAMMFeeAccrualDerivedFromReserveDelta(t *testing.T) {
	pool := AMMPoolRegistration{ID: "fee-pool", Asset0: "btc:native", Asset1: "token:usd", FeeBPS: 30}
	utxos := map[string]UTXO{
		"r0": {Output: TxOutput{Value: 100_000, AssetID: pool.Asset0, AMMReservePoolID: pool.ID}},
		"r1": {Output: TxOutput{Value: 200_000, AssetID: pool.Asset1, AMMReservePoolID: pool.ID}},
	}
	tx := Transaction{AMMAction: "pool_swap", AMMPoolID: pool.ID, Outputs: []TxOutput{
		{Value: 100_300, AssetID: pool.Asset0, AMMReservePoolID: pool.ID},
		{Value: 199_400, AssetID: pool.Asset1, AMMReservePoolID: pool.ID},
	}}
	asset, fee, err := ammFeeAccrualForSwap(tx, utxos, pool)
	if err != nil {
		t.Fatal(err)
	}
	if asset != pool.Asset0 || fee != 0 {
		t.Fatalf("expected floored fee 0 for tiny input; got %s %d", asset, fee)
	}
	tx.Outputs[0].Value = 110_300
	asset, fee, err = ammFeeAccrualForSwap(tx, utxos, pool)
	if err != nil {
		t.Fatal(err)
	}
	if asset != pool.Asset0 || fee != 30 {
		t.Fatalf("expected fee 30; got %s %d", asset, fee)
	}
}

func TestAMMFeeAccrualRejectsAmbiguousDelta(t *testing.T) {
	pool := AMMPoolRegistration{ID: "fee-pool", Asset0: "btc:native", Asset1: "token:usd", FeeBPS: 30}
	utxos := map[string]UTXO{"r0": {Output: TxOutput{Value: 100, AssetID: pool.Asset0, AMMReservePoolID: pool.ID}}, "r1": {Output: TxOutput{Value: 200, AssetID: pool.Asset1, AMMReservePoolID: pool.ID}}}
	tx := Transaction{Outputs: []TxOutput{{Value: 101, AssetID: pool.Asset0, AMMReservePoolID: pool.ID}, {Value: 201, AssetID: pool.Asset1, AMMReservePoolID: pool.ID}}}
	if _, _, err := ammFeeAccrualForSwap(tx, utxos, pool); err == nil {
		t.Fatal("expected ambiguous input asset rejection")
	}
}

func TestAMMFeeClaimPaysSpendableUTXOAndCannotDoubleClaim(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	owner := Address(pub)
	pool := AMMPoolRegistration{ID: "claim-pool", Asset0: AssetID, Asset1: "token:usd", FeeBPS: 30}
	lp := Outpoint{TxID: "claim-lp", Index: 0}
	c := NewGenesis(1)
	c.AMMPools[pool.ID] = pool
	c.UTXOs[Key(lp)] = UTXO{Outpoint: lp, Output: TxOutput{Value: 100, Address: owner, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID}}
	c.AMMFeeClaims = map[string]int64{ammFeeClaimKey(pool.ID, pool.Asset1, owner): 25}
	c.AMMFeeAccrued = map[string]int64{pool.ID + "|" + pool.Asset1: 25}
	tx := Transaction{AMMAction: "pool_fee_claim", AMMPoolID: pool.ID, AMMFeeAsset: pool.Asset1,
		Inputs:  []TxInput{{Previous: lp}},
		Outputs: []TxOutput{{Value: 100, Address: owner, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID}, {Value: 25, Address: owner, AssetID: pool.Asset1}}}
	if err := SignInput(&tx, 0, priv); err != nil {
		t.Fatal(err)
	}
	tx.RefreshID()
	if err := c.ValidateTransaction(tx); err != nil {
		t.Fatalf("valid fee claim rejected: %v", err)
	}
	if _, err := c.MineAt("btcminer", []Transaction{tx}, 60); err != nil {
		t.Fatalf("claim block rejected: %v", err)
	}
	if got := c.AssetBalance(owner, pool.Asset1); got != 25 {
		t.Fatalf("claimed asset UTXO balance = %d, want 25", got)
	}
	if got := c.AMMFeeClaimable(pool.ID, pool.Asset1, owner); got != 0 {
		t.Fatalf("claimable after payment = %d, want 0", got)
	}
	if got := c.AMMFeeAccrued[pool.ID+"|"+pool.Asset1]; got != 0 {
		t.Fatalf("outstanding fee ledger = %d, want 0", got)
	}
	if _, err := c.MineAt("btcminer", []Transaction{tx}, 120); err == nil {
		t.Fatal("double claim was accepted")
	}
}

func TestAMMFeeClaimsAccrueToLPOwnersAtSwapTime(t *testing.T) {
	c := NewGenesis(1)
	pool := AMMPoolRegistration{ID: "owner-snapshot", Asset0: AssetID, Asset1: "token:usd", FeeBPS: 30}
	c.AMMPools[pool.ID] = pool
	for i, item := range []struct {
		address string
		amount  int64
	}{{"btc-owner-a", 1}, {"btc-owner-b", 3}} {
		op := Outpoint{TxID: "lp-owner-" + string(rune('a'+i))}
		c.UTXOs[Key(op)] = UTXO{Outpoint: op, Output: TxOutput{Value: item.amount, Address: item.address, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID}}
	}
	balances, err := c.LPFeeBalances(pool.ID)
	if err != nil {
		t.Fatal(err)
	}
	alloc, _, err := AllocateLPFeeEntitlements(100, balances)
	if err != nil {
		t.Fatal(err)
	}
	if len(alloc) != 2 || alloc[0].Address != "btc-owner-a" || alloc[0].Amount != 25 || alloc[1].Address != "btc-owner-b" || alloc[1].Amount != 75 {
		t.Fatalf("unexpected owner allocation: %+v", alloc)
	}
}

func TestAMMFeeRemainderCarriesForwardWithoutLosingValue(t *testing.T) {
	claims := map[string]int64{}
	remainders := map[string]int64{}
	balances := map[string]int64{"btc-a": 2, "btc-b": 1}
	if err := accrueAMMFeeClaims(claims, remainders, "dust-pool", "token:usd", 10, balances); err != nil {
		t.Fatal(err)
	}
	key := "dust-pool|token:usd"
	if remainders[key] != 1 {
		t.Fatalf("first remainder = %d, want 1", remainders[key])
	}
	if claims[ammFeeClaimKey("dust-pool", "token:usd", "btc-a")] != 6 || claims[ammFeeClaimKey("dust-pool", "token:usd", "btc-b")] != 3 {
		t.Fatalf("unexpected first claims: %#v", claims)
	}
	if err := accrueAMMFeeClaims(claims, remainders, "dust-pool", "token:usd", 2, balances); err != nil {
		t.Fatal(err)
	}
	if remainders[key] != 0 {
		t.Fatalf("remainder after carry = %d, want 0", remainders[key])
	}
	if claims[ammFeeClaimKey("dust-pool", "token:usd", "btc-a")] != 8 || claims[ammFeeClaimKey("dust-pool", "token:usd", "btc-b")] != 4 {
		t.Fatalf("carried dust was not distributed: %#v", claims)
	}
}

func TestAMMFeeRemainderPersistsUntilLPExists(t *testing.T) {
	claims := map[string]int64{}
	remainders := map[string]int64{}
	if err := accrueAMMFeeClaims(claims, remainders, "empty-pool", "token:usd", 7, nil); err != nil {
		t.Fatal(err)
	}
	if remainders["empty-pool|token:usd"] != 0 || len(claims) != 0 {
		t.Fatalf("fee without LP holders should remain in accrued ledger, not be assigned: %#v %#v", claims, remainders)
	}
}
