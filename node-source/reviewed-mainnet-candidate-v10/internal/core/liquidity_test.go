package core

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"testing"
)

func TestLiquidityReserveRequiresConsensusDepositAndCanBeWithdrawn(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	addr := Address(pub)
	c := NewGenesis(1)
	// Seed a valid spendable native coin UTXO for deterministic consensus testing.
	seed := Transaction{Outputs: []TxOutput{{Value: 5 * Unit, Address: addr}}}
	seed.RefreshID()
	c.UTXOs[Key(Outpoint{seed.ID, 0})] = UTXO{Outpoint{seed.ID, 0}, seed.Outputs[0], false, 0}
	dep := Transaction{Inputs: []TxInput{{Previous: Outpoint{seed.ID, 0}}}, Outputs: []TxOutput{{Value: 3 * Unit, Address: addr, PoolID: "btc-native-liquidity"}, {Value: 2 * Unit, Address: addr}}, LiquidityAction: "add", PoolID: "btc-native-liquidity"}
	if err := SignInput(&dep, 0, priv); err != nil {
		t.Fatal(err)
	}
	if err := dep.Validate(c.UTXOs); err != nil {
		t.Fatal(err)
	}
	if err := validateLiquidityTransition(dep, c.UTXOs); err != nil {
		t.Fatal(err)
	}
	for _, in := range dep.Inputs {
		delete(c.UTXOs, Key(in.Previous))
	}
	for i, o := range dep.Outputs {
		op := Outpoint{dep.ID, uint32(i)}
		c.UTXOs[Key(op)] = UTXO{op, o, false, 1}
	}
	if got := c.LiquidityReserves()["btc-native-liquidity"]; got != 3*Unit {
		t.Fatalf("reserve=%d", got)
	}
	// A normal transaction cannot silently spend the tagged reserve.
	bad := Transaction{Inputs: []TxInput{{Previous: Outpoint{dep.ID, 0}}}, Outputs: []TxOutput{{Value: 3 * Unit, Address: addr}}}
	_ = SignInput(&bad, 0, priv)
	if err := validateLiquidityTransition(bad, c.UTXOs); err == nil {
		t.Fatal("expected protected reserve")
	}
	withdraw := Transaction{Inputs: []TxInput{{Previous: Outpoint{dep.ID, 0}}}, Outputs: []TxOutput{{Value: 3 * Unit, Address: addr}}, LiquidityAction: "remove", PoolID: "btc-native-liquidity"}
	_ = SignInput(&withdraw, 0, priv)
	if err := withdraw.Validate(c.UTXOs); err != nil {
		t.Fatal(err)
	}
	if err := validateLiquidityTransition(withdraw, c.UTXOs); err != nil {
		t.Fatal(err)
	}
}
func TestMinedBlockPersistsNativeLiquidityReserve(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	a := Address(pub)
	c := NewGenesis(1)
	seed := Transaction{Outputs: []TxOutput{{Value: 5 * Unit, Address: a}}}
	seed.RefreshID()
	c.UTXOs[Key(Outpoint{seed.ID, 0})] = UTXO{Outpoint{seed.ID, 0}, seed.Outputs[0], false, 0}
	d := Transaction{Inputs: []TxInput{{Previous: Outpoint{seed.ID, 0}}}, Outputs: []TxOutput{{Value: 4 * Unit, Address: a, PoolID: "reserve"}, {Value: Unit, Address: a}}, LiquidityAction: "add", PoolID: "reserve"}
	_ = SignInput(&d, 0, priv)
	if _, e := c.Mine(a, []Transaction{d}); e != nil {
		t.Fatal(e)
	}
	if got := c.LiquidityReserves()["reserve"]; got != 4*Unit {
		t.Fatalf("expected reserve in canonical UTXO set, got %d", got)
	}
}

func TestCoinbaseCannotCreateLiquidityReservesOrRewriteItsID(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	c := NewGenesis(1)
	cb := Transaction{Outputs: []TxOutput{{Value: Reward(1), Address: Address(pub), PoolID: "fake"}}}
	cb.RefreshID()
	b := Block{NetworkID: NetworkID, Height: 1, Timestamp: 1, PrevHash: c.Blocks[0].Hash, Transactions: []Transaction{cb}}
	for {
		b.Hash = blockHash(b)
		if HasWork(b.Hash, c.Difficulty) {
			break
		}
		b.Nonce++
	}
	if err := c.AddBlock(b); err == nil {
		t.Fatal("coinbase must not create tagged liquidity")
	}

	cb = Transaction{Outputs: []TxOutput{{Value: Reward(1), Address: Address(pub)}}}
	cb.RefreshID()
	cb.ID = "tampered"
	b = Block{Height: 1, Timestamp: 1, PrevHash: c.Blocks[0].Hash, Transactions: []Transaction{cb}}
	for {
		b.Hash = blockHash(b)
		if HasWork(b.Hash, c.Difficulty) {
			break
		}
		b.Nonce++
	}
	if err := c.AddBlock(b); err == nil {
		t.Fatal("coinbase ID mismatch must be rejected")
	}
}

func TestLiquidityPoolsExposeDeterministicLiveUTXOAccounting(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	a := Address(pub)
	c := NewGenesis(1)
	for i, v := range []int64{2 * Unit, 3 * Unit} {
		tx := Transaction{Outputs: []TxOutput{{Value: v, Address: a, PoolID: "pool-z"}}}
		tx.RefreshID()
		op := Outpoint{tx.ID, 0}
		c.UTXOs[Key(op)] = UTXO{Outpoint: op, Output: tx.Outputs[0], Height: uint64(i)}
	}
	pools := c.LiquidityPools()
	if len(pools) != 1 || pools[0].Reserve != 5*Unit || pools[0].UTXOCount != 2 || pools[0].Asset != "BTC" {
		t.Fatalf("unexpected pool view: %+v", pools)
	}
	if got := c.LiquidityUTXOs("pool-z"); len(got) != 2 {
		t.Fatalf("expected 2 backing UTXOs, got %d", len(got))
	}
}

func TestLiquidityOwnershipCannotBeRedirectedOrMixed(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	owner := Address(pub)
	otherPub, _, _ := ed25519.GenerateKey(rand.Reader)
	other := Address(otherPub)
	c := NewGenesis(1)
	seed := Transaction{Outputs: []TxOutput{{Value: 5 * Unit, Address: owner}}}
	seed.RefreshID()
	op := Outpoint{seed.ID, 0}
	c.UTXOs[Key(op)] = UTXO{Outpoint: op, Output: seed.Outputs[0]}

	deposit := Transaction{Inputs: []TxInput{{Previous: op}}, Outputs: []TxOutput{{Value: 4 * Unit, Address: owner, PoolID: "owned-pool"}, {Value: Unit, Address: owner}}, LiquidityAction: "add", PoolID: "owned-pool"}
	if err := SignInput(&deposit, 0, priv); err != nil {
		t.Fatal(err)
	}
	if err := validateLiquidityTransition(deposit, c.UTXOs); err != nil {
		t.Fatal(err)
	}
	reserveOut := Outpoint{deposit.ID, 0}
	reserve := UTXO{Outpoint: reserveOut, Output: deposit.Outputs[0]}

	redirect := Transaction{Inputs: []TxInput{{Previous: reserveOut}}, Outputs: []TxOutput{{Value: 4 * Unit, Address: other}}, LiquidityAction: "remove", PoolID: "owned-pool"}
	if err := SignInput(&redirect, 0, priv); err != nil {
		t.Fatal(err)
	}
	if err := validateLiquidityTransition(redirect, map[string]UTXO{Key(reserveOut): reserve}); err == nil {
		t.Fatal("withdrawal redirected to a different address")
	}

	redirectDeposit := Transaction{Inputs: []TxInput{{Previous: Outpoint{seed.ID, 0}}}, Outputs: []TxOutput{{Value: 5 * Unit, Address: other, PoolID: "owned-pool"}}, LiquidityAction: "add", PoolID: "owned-pool"}
	if err := SignInput(&redirectDeposit, 0, priv); err != nil {
		t.Fatal(err)
	}
	if err := validateLiquidityTransition(redirectDeposit, c.UTXOs); err == nil {
		t.Fatal("deposit must not assign reserve ownership to another address")
	}

	otherSeed := Transaction{Outputs: []TxOutput{{Value: Unit, Address: other}}}
	otherSeed.RefreshID()
	otherOut := Outpoint{otherSeed.ID, 0}
	mixed := Transaction{Inputs: []TxInput{{Previous: op}, {Previous: otherOut}}, Outputs: []TxOutput{{Value: 6 * Unit, Address: owner, PoolID: "owned-pool"}}, LiquidityAction: "add", PoolID: "owned-pool"}
	_ = SignInput(&mixed, 0, priv)
	mixed.Inputs[1].PublicKey = hex.EncodeToString(otherPub)
	mixed.Inputs[1].Signature = hex.EncodeToString(ed25519.Sign(ed25519.PrivateKey(make([]byte, ed25519.PrivateKeySize)), mixed.signingBytes(1)))
	mixed.RefreshID()
	utxos := map[string]UTXO{Key(op): c.UTXOs[Key(op)], Key(otherOut): {Outpoint: otherOut, Output: otherSeed.Outputs[0]}}
	if err := validateLiquidityTransition(mixed, utxos); err == nil {
		t.Fatal("mixed-owner liquidity inputs must be rejected")
	}
}

func TestLiquidityOwnersAreDerivedFromCanonicalUTXOs(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	addr := Address(pub)
	c := NewGenesis(1)
	for i, value := range []int64{Unit, 2 * Unit} {
		tx := Transaction{Outputs: []TxOutput{{Value: value, Address: addr, PoolID: "owner-index"}}}
		tx.RefreshID()
		op := Outpoint{TxID: tx.ID, Index: uint32(i)}
		c.UTXOs[Key(op)] = UTXO{Outpoint: op, Output: tx.Outputs[0]}
	}
	owners := c.LiquidityOwners("owner-index")
	if len(owners) != 1 || owners[0].Address != addr || owners[0].Reserve != 3*Unit || owners[0].UTXOCount != 2 {
		t.Fatalf("unexpected owner index: %+v", owners)
	}
}

func TestLiquidityPositionsAreProportionalAndDeterministic(t *testing.T) {
	pubA, _, _ := ed25519.GenerateKey(rand.Reader)
	pubB, _, _ := ed25519.GenerateKey(rand.Reader)
	a, b := Address(pubA), Address(pubB)
	c := NewGenesis(1)
	for i, item := range []struct {
		address string
		value   int64
	}{{a, 3 * Unit}, {b, Unit}} {
		tx := Transaction{Outputs: []TxOutput{{Value: item.value, Address: item.address, PoolID: "share-view"}}}
		tx.RefreshID()
		op := Outpoint{TxID: tx.ID, Index: uint32(i)}
		c.UTXOs[Key(op)] = UTXO{Outpoint: op, Output: tx.Outputs[0]}
	}
	positions := c.LiquidityPositions("share-view")
	if len(positions) != 2 {
		t.Fatalf("positions=%+v", positions)
	}
	byAddress := map[string]int64{}
	for _, p := range positions {
		byAddress[p.Address] = p.ShareUnits
		if p.ShareScale != Unit {
			t.Fatalf("wrong scale: %+v", p)
		}
	}
	if byAddress[a] != 75_000_000 || byAddress[b] != 25_000_000 {
		t.Fatalf("unexpected proportional positions: %+v", positions)
	}
	if got := c.LiquidityPositions("empty"); len(got) != 0 {
		t.Fatalf("empty pool should return empty positions: %+v", got)
	}
}
