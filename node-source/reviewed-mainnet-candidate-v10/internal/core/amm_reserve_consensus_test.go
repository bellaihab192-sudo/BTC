package core

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
)

func TestAMMPoolFundingAndCloseAreUTXOConsensusTransitions(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	owner := Address(pub)
	pool := AMMPoolRegistration{ID: "btc-usd-test", Asset0: "btc:native", Asset1: "token:usd", FeeBPS: 30}
	p0 := Outpoint{TxID: "seed-btc", Index: 0}
	p1 := Outpoint{TxID: "seed-usd", Index: 0}
	utxos := map[string]UTXO{
		Key(p0): {Outpoint: p0, Output: TxOutput{Value: 500, Address: owner}},
		Key(p1): {Outpoint: p1, Output: TxOutput{Value: 700, Address: owner, AssetID: "token:usd"}},
	}
	pools := map[string]AMMPoolRegistration{pool.ID: pool}
	fund := Transaction{AMMAction: "pool_fund", AMMPoolID: pool.ID,
		Inputs: []TxInput{{Previous: p0}, {Previous: p1}},
		Outputs: []TxOutput{
			{Value: 400, Address: owner, AMMReservePoolID: pool.ID},
			{Value: 600, Address: owner, AssetID: "token:usd", AMMReservePoolID: pool.ID},
			{Value: 100, Address: owner},
			{Value: 100, Address: owner, AssetID: "token:usd"},
			{Value: 489, Address: owner, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID},
		}}
	for i := range fund.Inputs {
		if err := SignInput(&fund, i, priv); err != nil {
			t.Fatal(err)
		}
	}
	fund.RefreshID()
	if err := fund.Validate(utxos); err != nil {
		t.Fatalf("fund transaction invalid: %v", err)
	}
	if err := validateAMMTransition(fund, utxos, pools); err != nil {
		t.Fatalf("fund transition invalid: %v", err)
	}
	if err := validateAMMTransition(Transaction{Inputs: fund.Inputs, Outputs: []TxOutput{{Value: 400, Address: owner, AMMReservePoolID: pool.ID}}}, utxos, pools); err == nil {
		t.Fatal("untagged action created a reserve")
	}

	reserve0 := Outpoint{TxID: "funded-tx", Index: 0}
	reserve1 := Outpoint{TxID: "funded-tx", Index: 1}
	lpOutpoint := Outpoint{TxID: "funded-tx", Index: 2}
	reserveUTXOs := map[string]UTXO{
		Key(reserve0):   {Outpoint: reserve0, Output: fund.Outputs[0]},
		Key(reserve1):   {Outpoint: reserve1, Output: fund.Outputs[1]},
		Key(lpOutpoint): {Outpoint: lpOutpoint, Output: fund.Outputs[4]},
	}
	closeTx := Transaction{AMMAction: "pool_close", AMMPoolID: pool.ID,
		Inputs:  []TxInput{{Previous: reserve0}, {Previous: reserve1}, {Previous: lpOutpoint}},
		Outputs: []TxOutput{{Value: 400, Address: owner}, {Value: 600, Address: owner, AssetID: "token:usd"}},
	}
	for i := range closeTx.Inputs {
		if err := SignInput(&closeTx, i, priv); err != nil {
			t.Fatal(err)
		}
	}
	closeTx.RefreshID()
	if err := closeTx.Validate(reserveUTXOs); err != nil {
		t.Fatalf("close transaction invalid: %v", err)
	}
	if err := validateAMMTransition(closeTx, reserveUTXOs, pools); err != nil {
		t.Fatalf("close transition invalid: %v", err)
	}
	ordinarySpend := closeTx
	ordinarySpend.AMMAction = ""
	ordinarySpend.AMMPoolID = ""
	ordinarySpend.RefreshID()
	if err := validateAMMTransition(ordinarySpend, reserveUTXOs, pools); err == nil {
		t.Fatal("ordinary transaction spent AMM reserve")
	}
}

func TestAMMPoolFundingIsCommittedByBlockAndReserveView(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	owner := Address(pub)
	c := NewGenesis(1)
	pool := AMMPoolRegistration{ID: "btc-usd-block", Asset0: "btc:native", Asset1: "token:usd", FeeBPS: 25}
	c.AMMPools[pool.ID] = pool
	p0, p1 := Outpoint{TxID: "seed-native", Index: 0}, Outpoint{TxID: "seed-usd", Index: 0}
	c.UTXOs[Key(p0)] = UTXO{Outpoint: p0, Output: TxOutput{Value: 500, Address: owner}}
	c.UTXOs[Key(p1)] = UTXO{Outpoint: p1, Output: TxOutput{Value: 700, Address: owner, AssetID: "token:usd"}}
	tx := Transaction{AMMAction: "pool_fund", AMMPoolID: pool.ID,
		Inputs: []TxInput{{Previous: p0}, {Previous: p1}},
		Outputs: []TxOutput{
			{Value: 400, Address: owner, AMMReservePoolID: pool.ID},
			{Value: 600, Address: owner, AssetID: "token:usd", AMMReservePoolID: pool.ID},
			{Value: 100, Address: owner}, {Value: 100, Address: owner, AssetID: "token:usd"},
			{Value: 489, Address: owner, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID},
		}}
	for i := range tx.Inputs {
		if err := SignInput(&tx, i, priv); err != nil {
			t.Fatal(err)
		}
	}
	tx.RefreshID()
	if _, err := c.MineAt("btcminer", []Transaction{tx}, 60); err != nil {
		t.Fatalf("block rejected valid pool funding: %v", err)
	}
	views := c.AMMReserves()
	if len(views) != 1 || views[0].Reserve0 != 400 || views[0].Reserve1 != 600 || views[0].UTXOCount != 2 || views[0].LPSupply != 489 || views[0].LPUTXOCount != 1 {
		t.Fatalf("unexpected canonical reserve view: %+v", views)
	}
	if got := c.LPSharesBalance(owner, pool.ID); got != 489 {
		t.Fatalf("canonical LP balance=%d, want 489", got)
	}
	for _, u := range c.UTXOs {
		if u.Output.AMMReservePoolID == pool.ID {
			spend := Transaction{Inputs: []TxInput{{Previous: u.Outpoint}}, Outputs: []TxOutput{{Value: u.Output.Value, Address: owner, AssetID: u.Output.AssetID}}}
			if err := SignInput(&spend, 0, priv); err != nil {
				t.Fatal(err)
			}
			spend.RefreshID()
			if err := c.ValidateTransaction(spend); err == nil {
				t.Fatal("ordinary spend of canonical AMM reserve accepted")
			}
		}
	}
}

func TestAMMSwapIsValidatedAgainstCanonicalReserves(t *testing.T) {
	reservePub, reservePriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	traderPub, traderPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	reserveOwner, trader := Address(reservePub), Address(traderPub)
	pool := AMMPoolRegistration{ID: "btc-usd-swap", Asset0: "btc:native", Asset1: "token:usd", FeeBPS: 30}
	r0, r1, ti := Outpoint{TxID: "reserve-a", Index: 0}, Outpoint{TxID: "reserve-b", Index: 0}, Outpoint{TxID: "trader-in", Index: 0}
	utxos := map[string]UTXO{
		Key(r0): {Outpoint: r0, Output: TxOutput{Value: 100_000, Address: reserveOwner, AMMReservePoolID: pool.ID}},
		Key(r1): {Outpoint: r1, Output: TxOutput{Value: 200_000, Address: reserveOwner, AssetID: pool.Asset1, AMMReservePoolID: pool.ID}},
		Key(ti): {Outpoint: ti, Output: TxOutput{Value: 10_000, Address: trader}},
	}
	// 10,000 native units in against reserves 100,000 / 200,000 at 30 bps
	// produces 18,132 units out using integer-floor constant-product math.
	tx := Transaction{AMMAction: "pool_swap", AMMPoolID: pool.ID,
		Inputs: []TxInput{{Previous: r0}, {Previous: r1}, {Previous: ti}},
		Outputs: []TxOutput{
			{Value: 110_000, Address: reserveOwner, AMMReservePoolID: pool.ID},
			{Value: 181_868, Address: reserveOwner, AssetID: pool.Asset1, AMMReservePoolID: pool.ID},
			{Value: 18_132, Address: trader, AssetID: pool.Asset1},
		}}
	for i := range tx.Inputs {
		key := reservePriv
		if i == 2 {
			key = traderPriv
		}
		if err := SignInput(&tx, i, key); err != nil {
			t.Fatal(err)
		}
	}
	tx.RefreshID()
	if err := tx.Validate(utxos); err != nil {
		t.Fatalf("valid swap transaction rejected: %v", err)
	}
	if err := validateAMMTransition(tx, utxos, map[string]AMMPoolRegistration{pool.ID: pool}); err != nil {
		t.Fatalf("valid swap rejected: %v", err)
	}

	bad := tx
	bad.Outputs = append([]TxOutput(nil), tx.Outputs...)
	bad.Outputs[2].Value++
	bad.Outputs[1].Value--
	bad.RefreshID()
	for i := range bad.Inputs {
		key := reservePriv
		if i == 2 {
			key = traderPriv
		}
		if err := SignInput(&bad, i, key); err != nil {
			t.Fatal(err)
		}
	}
	bad.RefreshID()
	if err := validateAMMTransition(bad, utxos, map[string]AMMPoolRegistration{pool.ID: pool}); err == nil {
		t.Fatal("swap with incorrect constant-product output was accepted")
	}
}

func TestAMMSwapCommitsUpdatedReservesIntoBlockUTXOSet(t *testing.T) {
	reservePub, reservePriv, _ := ed25519.GenerateKey(rand.Reader)
	traderPub, traderPriv, _ := ed25519.GenerateKey(rand.Reader)
	reserveOwner, trader := Address(reservePub), Address(traderPub)
	pool := AMMPoolRegistration{ID: "btc-usd-block-swap", Asset0: "btc:native", Asset1: "token:usd", FeeBPS: 30}
	r0, r1, ti := Outpoint{TxID: "block-reserve-a", Index: 0}, Outpoint{TxID: "block-reserve-b", Index: 0}, Outpoint{TxID: "block-trader-in", Index: 0}
	c := NewGenesis(1)
	c.AMMPools[pool.ID] = pool
	c.UTXOs[Key(r0)] = UTXO{Outpoint: r0, Output: TxOutput{Value: 100_000, Address: reserveOwner, AMMReservePoolID: pool.ID}}
	c.UTXOs[Key(r1)] = UTXO{Outpoint: r1, Output: TxOutput{Value: 200_000, Address: reserveOwner, AssetID: pool.Asset1, AMMReservePoolID: pool.ID}}
	c.UTXOs[Key(ti)] = UTXO{Outpoint: ti, Output: TxOutput{Value: 10_000, Address: trader}}
	lpOwnerPub, lpOwnerPriv, _ := ed25519.GenerateKey(rand.Reader)
	lpOwner := Address(lpOwnerPub)
	lpOut := Outpoint{TxID: "block-lp-owner", Index: 0}
	c.UTXOs[Key(lpOut)] = UTXO{Outpoint: lpOut, Output: TxOutput{Value: 100, Address: lpOwner, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID}}
	tx := Transaction{AMMAction: "pool_swap", AMMPoolID: pool.ID,
		Inputs: []TxInput{{Previous: r0}, {Previous: r1}, {Previous: ti}},
		Outputs: []TxOutput{
			{Value: 110_000, Address: reserveOwner, AMMReservePoolID: pool.ID},
			{Value: 181_868, Address: reserveOwner, AssetID: pool.Asset1, AMMReservePoolID: pool.ID},
			{Value: 18_132, Address: trader, AssetID: pool.Asset1},
		}}
	for i := range tx.Inputs {
		key := reservePriv
		if i == 2 {
			key = traderPriv
		}
		if err := SignInput(&tx, i, key); err != nil {
			t.Fatal(err)
		}
	}
	tx.RefreshID()
	if _, err := c.MineAt("btcminer", []Transaction{tx}, 60); err != nil {
		t.Fatalf("block rejected valid AMM swap: %v", err)
	}
	view := c.AMMReserves()
	if len(view) != 1 || view[0].Reserve0 != 110_000 || view[0].Reserve1 != 181_868 || view[0].UTXOCount != 2 {
		t.Fatalf("canonical reserve state not updated by swap: %+v", view)
	}
	if got := c.AMMFeeClaimable(pool.ID, AssetID, lpOwner); got != 30 {
		t.Fatalf("LP fee credit = %d, want 30", got)
	}
	claim := Transaction{AMMAction: "pool_fee_claim", AMMPoolID: pool.ID, AMMFeeAsset: AssetID,
		Inputs: []TxInput{{Previous: lpOut}}, Outputs: []TxOutput{
			{Value: 100, Address: lpOwner, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID},
			{Value: 30, Address: lpOwner},
		}}
	if err := SignInput(&claim, 0, lpOwnerPriv); err != nil {
		t.Fatal(err)
	}
	claim.RefreshID()
	if _, err := c.MineAt("btcminer", []Transaction{claim}, 120); err != nil {
		t.Fatalf("LP fee claim rejected: %v", err)
	}
	if got := c.Balance(lpOwner); got != 30 {
		t.Fatalf("claimed native BTC balance = %d, want 30", got)
	}
	if got := c.AMMFeeClaimable(pool.ID, AssetID, lpOwner); got != 0 {
		t.Fatalf("LP claimable after payout = %d, want 0", got)
	}
}

func TestAMMReservesCheckedRejectsOrphanAndWrongAssetTags(t *testing.T) {
	c := NewGenesis(1)
	p := AMMPoolRegistration{ID: "checked-pool", Asset0: AssetID, Asset1: "token:usd", FeeBPS: 30}
	c.AMMPools[p.ID] = p
	op := Outpoint{TxID: "orphan-reserve", Index: 0}
	c.UTXOs[Key(op)] = UTXO{Outpoint: op, Output: TxOutput{Value: 10, Address: "btcowner", AssetID: "token:other", AMMReservePoolID: p.ID}}
	if _, err := c.AMMReservesChecked(); err == nil {
		t.Fatal("reserve with an asset outside the registered pair was accepted")
	}
	delete(c.UTXOs, Key(op))
	op = Outpoint{TxID: "unknown-pool-reserve", Index: 0}
	c.UTXOs[Key(op)] = UTXO{Outpoint: op, Output: TxOutput{Value: 10, Address: "btcowner", AMMReservePoolID: "not-registered"}}
	if _, err := c.AMMReservesChecked(); err == nil {
		t.Fatal("reserve tagged to an unregistered pool was accepted")
	}
}

func TestAMMReservesCheckedRejectsIntegerOverflow(t *testing.T) {
	c := NewGenesis(1)
	p := AMMPoolRegistration{ID: "overflow-pool", Asset0: AssetID, Asset1: "token:usd", FeeBPS: 30}
	c.AMMPools[p.ID] = p
	for i, value := range []int64{int64(^uint64(0) >> 1), 1} {
		op := Outpoint{TxID: "overflow-reserve-" + string(rune('a'+i)), Index: 0}
		c.UTXOs[Key(op)] = UTXO{Outpoint: op, Output: TxOutput{Value: value, Address: "btcowner", AMMReservePoolID: p.ID}}
	}
	if _, err := c.AMMReservesChecked(); err == nil {
		t.Fatal("overflowing reserve total was accepted")
	}
}

func TestLPShareTransferPreservesConsensusSupply(t *testing.T) {
	ownerPub, ownerPriv, _ := ed25519.GenerateKey(rand.Reader)
	receiverPub, _, _ := ed25519.GenerateKey(rand.Reader)
	owner, receiver := Address(ownerPub), Address(receiverPub)
	poolID := "lp-transfer-pool"
	asset := LPAssetID(poolID)
	op := Outpoint{TxID: "lp-seed", Index: 0}
	utxos := map[string]UTXO{Key(op): {Outpoint: op, Output: TxOutput{Value: 1000, Address: owner, AssetID: asset, LPTokenPoolID: poolID}}}
	tx := Transaction{Inputs: []TxInput{{Previous: op}}, Outputs: []TxOutput{
		{Value: 600, Address: receiver, AssetID: asset, LPTokenPoolID: poolID},
		{Value: 400, Address: owner, AssetID: asset, LPTokenPoolID: poolID},
	}}
	if err := SignInput(&tx, 0, ownerPriv); err != nil {
		t.Fatal(err)
	}
	tx.RefreshID()
	if err := tx.Validate(utxos); err != nil {
		t.Fatalf("valid LP transfer rejected: %v", err)
	}
	pool := AMMPoolRegistration{ID: poolID, Asset0: AssetID, Asset1: "token:usd"}
	if err := validateAMMTransition(tx, utxos, map[string]AMMPoolRegistration{poolID: pool}); err != nil {
		t.Fatalf("LP transfer changed supply: %v", err)
	}

	stripped := tx
	stripped.Outputs = []TxOutput{{Value: 1000, Address: receiver, AssetID: asset}}
	stripped.RefreshID()
	if err := SignInput(&stripped, 0, ownerPriv); err != nil {
		t.Fatal(err)
	}
	stripped.RefreshID()
	if err := validateAMMTransition(stripped, utxos, map[string]AMMPoolRegistration{poolID: pool}); err == nil {
		t.Fatal("LP pool tag stripping accepted")
	}
}

func TestLPShareMintCannotBeForgedByOrdinaryTransaction(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	owner := Address(pub)
	poolID := "lp-forgery-pool"
	tx := Transaction{Inputs: []TxInput{{Previous: Outpoint{TxID: "ordinary", Index: 0}}}, Outputs: []TxOutput{{Value: 10, Address: owner, AssetID: LPAssetID(poolID), LPTokenPoolID: poolID}}}
	utxos := map[string]UTXO{Key(tx.Inputs[0].Previous): {Outpoint: tx.Inputs[0].Previous, Output: TxOutput{Value: 10, Address: owner}}}
	if err := SignInput(&tx, 0, priv); err != nil {
		t.Fatal(err)
	}
	tx.RefreshID()
	if err := tx.Validate(utxos); err == nil {
		t.Fatal("ordinary transaction forged LP supply")
	}
}

func TestAMMAdditionalLiquidityMintsProportionalConsensusShares(t *testing.T) {
	reservePub, reservePriv, _ := ed25519.GenerateKey(rand.Reader)
	providerPub, providerPriv, _ := ed25519.GenerateKey(rand.Reader)
	reserveOwner, provider := Address(reservePub), Address(providerPub)
	pool := AMMPoolRegistration{ID: "add-test", Asset0: AssetID, Asset1: "token:usd", FeeBPS: 30}
	r0, r1 := Outpoint{TxID: "r0", Index: 0}, Outpoint{TxID: "r1", Index: 0}
	p0, p1 := Outpoint{TxID: "p0", Index: 0}, Outpoint{TxID: "p1", Index: 0}
	lp := Outpoint{TxID: "lp0", Index: 0}
	utxos := map[string]UTXO{
		Key(r0): {Outpoint: r0, Output: TxOutput{Value: 1000, Address: reserveOwner, AMMReservePoolID: pool.ID}},
		Key(r1): {Outpoint: r1, Output: TxOutput{Value: 2000, Address: reserveOwner, AssetID: pool.Asset1, AMMReservePoolID: pool.ID}},
		Key(p0): {Outpoint: p0, Output: TxOutput{Value: 100, Address: provider}},
		Key(p1): {Outpoint: p1, Output: TxOutput{Value: 200, Address: provider, AssetID: pool.Asset1}},
		Key(lp): {Outpoint: lp, Output: TxOutput{Value: 1000, Address: reserveOwner, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID}},
	}
	tx := Transaction{AMMAction: "pool_add", AMMPoolID: pool.ID,
		Inputs: []TxInput{{Previous: r0}, {Previous: r1}, {Previous: p0}, {Previous: p1}},
		Outputs: []TxOutput{
			{Value: 1100, Address: reserveOwner, AMMReservePoolID: pool.ID},
			{Value: 2200, Address: reserveOwner, AssetID: pool.Asset1, AMMReservePoolID: pool.ID},
			{Value: 100, Address: provider, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID},
		}}
	for i := range tx.Inputs {
		priv := reservePriv
		if i >= 2 {
			priv = providerPriv
		}
		if err := SignInput(&tx, i, priv); err != nil {
			t.Fatal(err)
		}
	}
	tx.RefreshID()
	if err := tx.Validate(utxos); err != nil {
		t.Fatalf("valid add transaction: %v", err)
	}
	pools := map[string]AMMPoolRegistration{pool.ID: pool}
	if err := validateAMMTransition(tx, utxos, pools); err != nil {
		t.Fatalf("valid add transition: %v", err)
	}
	bad := tx
	bad.Outputs = append([]TxOutput(nil), tx.Outputs...)
	bad.Outputs[2].Value++
	bad.RefreshID()
	if err := validateAMMTransition(bad, utxos, pools); err == nil {
		t.Fatal("over-minting LP shares accepted")
	}
}

func TestAMMPartialLiquidityRemovalBurnsSharesProportionally(t *testing.T) {
	reservePub, reservePriv, _ := ed25519.GenerateKey(rand.Reader)
	providerPub, providerPriv, _ := ed25519.GenerateKey(rand.Reader)
	reserveOwner, provider := Address(reservePub), Address(providerPub)
	pool := AMMPoolRegistration{ID: "remove-test", Asset0: AssetID, Asset1: "token:usd", FeeBPS: 30}
	r0, r1 := Outpoint{TxID: "rr0", Index: 0}, Outpoint{TxID: "rr1", Index: 0}
	lpOwner, lpProvider := Outpoint{TxID: "lp-owner", Index: 0}, Outpoint{TxID: "lp-provider", Index: 0}
	utxos := map[string]UTXO{
		Key(r0):         {Outpoint: r0, Output: TxOutput{Value: 1100, Address: reserveOwner, AMMReservePoolID: pool.ID}},
		Key(r1):         {Outpoint: r1, Output: TxOutput{Value: 2200, Address: reserveOwner, AssetID: pool.Asset1, AMMReservePoolID: pool.ID}},
		Key(lpOwner):    {Outpoint: lpOwner, Output: TxOutput{Value: 1000, Address: reserveOwner, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID}},
		Key(lpProvider): {Outpoint: lpProvider, Output: TxOutput{Value: 100, Address: provider, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID}},
	}
	tx := Transaction{AMMAction: "pool_remove", AMMPoolID: pool.ID,
		Inputs: []TxInput{{Previous: r0}, {Previous: r1}, {Previous: lpProvider}},
		Outputs: []TxOutput{
			{Value: 1000, Address: reserveOwner, AMMReservePoolID: pool.ID},
			{Value: 2000, Address: reserveOwner, AssetID: pool.Asset1, AMMReservePoolID: pool.ID},
			{Value: 100, Address: provider},
			{Value: 200, Address: provider, AssetID: pool.Asset1},
		}}
	for i := range tx.Inputs {
		priv := reservePriv
		if i == 2 {
			priv = providerPriv
		}
		if err := SignInput(&tx, i, priv); err != nil {
			t.Fatal(err)
		}
	}
	tx.RefreshID()
	if err := tx.Validate(utxos); err != nil {
		t.Fatalf("valid remove transaction: %v", err)
	}
	pools := map[string]AMMPoolRegistration{pool.ID: pool}
	if err := validateAMMTransition(tx, utxos, pools); err != nil {
		t.Fatalf("valid remove transition: %v", err)
	}
	bad := tx
	bad.Outputs = append([]TxOutput(nil), tx.Outputs...)
	bad.Outputs[2].Value++
	bad.RefreshID()
	if err := validateAMMTransition(bad, utxos, pools); err == nil {
		t.Fatal("excess proportional withdrawal accepted")
	}
}

func TestAMMLPPositionCheckedIncludesFeesRetainedInReserves(t *testing.T) {
	c := NewGenesis(1)
	pool := AMMPoolRegistration{ID: "position-fees", Asset0: AssetID, Asset1: "token:usd", FeeBPS: 30}
	c.AMMPools[pool.ID] = pool
	ownerPub, _, _ := ed25519.GenerateKey(rand.Reader)
	providerPub, _, _ := ed25519.GenerateKey(rand.Reader)
	owner, provider := Address(ownerPub), Address(providerPub)
	reserve0, reserve1 := Outpoint{TxID: "position-r0"}, Outpoint{TxID: "position-r1"}
	lp0, lp1 := Outpoint{TxID: "position-lp0"}, Outpoint{TxID: "position-lp1"}
	c.UTXOs[Key(reserve0)] = UTXO{Outpoint: reserve0, Output: TxOutput{Value: 1100, Address: owner, AMMReservePoolID: pool.ID}}
	c.UTXOs[Key(reserve1)] = UTXO{Outpoint: reserve1, Output: TxOutput{Value: 2200, Address: owner, AssetID: pool.Asset1, AMMReservePoolID: pool.ID}}
	c.UTXOs[Key(lp0)] = UTXO{Outpoint: lp0, Output: TxOutput{Value: 100, Address: provider, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID}}
	c.UTXOs[Key(lp1)] = UTXO{Outpoint: lp1, Output: TxOutput{Value: 300, Address: owner, AssetID: LPAssetID(pool.ID), LPTokenPoolID: pool.ID}}

	position, err := c.AMMLPPositionChecked(provider, pool.ID)
	if err != nil {
		t.Fatal(err)
	}
	if position.Shares != 100 || position.TotalSupply != 400 || position.ClaimAsset0 != 275 || position.ClaimAsset1 != 550 {
		t.Fatalf("unexpected LP position: %+v", position)
	}
	if _, err := c.AMMLPPositionChecked(provider, "missing"); err == nil {
		t.Fatal("unknown pool position accepted")
	}
}
