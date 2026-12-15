package core

import "testing"

func TestAuditAMMPoolReportsCanonicalCustodyAndLPState(t *testing.T) {
	c := NewGenesis(1)
	p := AMMPoolRegistration{ID: "audit-pool", Asset0: AssetID, Asset1: "token:usd", FeeBPS: 30}
	c.AMMPools[p.ID] = p
	r0, r1, lp := Outpoint{TxID: "r0"}, Outpoint{TxID: "r1"}, Outpoint{TxID: "lp"}
	c.UTXOs[Key(r0)] = UTXO{Outpoint: r0, Output: TxOutput{Value: 500, Address: "btc-custody-a", AssetID: p.Asset0, AMMReservePoolID: p.ID}}
	c.UTXOs[Key(r1)] = UTXO{Outpoint: r1, Output: TxOutput{Value: 900, Address: "btc-custody-b", AssetID: p.Asset1, AMMReservePoolID: p.ID}}
	c.UTXOs[Key(lp)] = UTXO{Outpoint: lp, Output: TxOutput{Value: 100, Address: "btc-lp", AssetID: LPAssetID(p.ID), LPTokenPoolID: p.ID}}
	c.AMMFeeAccrued = map[string]int64{p.ID + "|" + p.Asset0: 7}
	c.AMMFeeClaims = map[string]int64{ammFeeClaimKey(p.ID, p.Asset0, "btc-lp"): 5}
	c.AMMFeeRemainder = map[string]int64{p.ID + "|" + p.Asset0: 2}
	a, err := c.AuditAMMPool(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if a.Reserve0 != 500 || a.Reserve1 != 900 || a.LPSupply != 100 || a.LPBalances["btc-lp"] != 100 {
		t.Fatalf("wrong audit totals: %+v", a)
	}
	if a.CustodyMode != "multiple-addresses" || len(a.ReserveOwners) != 2 {
		t.Fatalf("wrong custody classification: %+v", a)
	}
	if a.FeeAccrued0 != 7 || a.FeeClaimable0 != 5 || a.FeeRemainder0 != 2 {
		t.Fatalf("wrong fee audit: %+v", a)
	}
}

func TestAuditAMMPoolsStableOrderAndMissingPool(t *testing.T) {
	c := NewGenesis(1)
	c.AMMPools["z-pool"] = AMMPoolRegistration{ID: "z-pool", Asset0: AssetID, Asset1: "token:z"}
	c.AMMPools["a-pool"] = AMMPoolRegistration{ID: "a-pool", Asset0: AssetID, Asset1: "token:a"}
	reports, err := c.AuditAMMPools()
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 2 || reports[0].PoolID != "a-pool" || reports[1].PoolID != "z-pool" {
		t.Fatalf("unstable audit order: %+v", reports)
	}
	if _, err := c.AuditAMMPool("missing"); err == nil {
		t.Fatal("expected unknown pool error")
	}
}
