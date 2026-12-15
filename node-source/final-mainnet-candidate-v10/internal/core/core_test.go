package core

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
)

func TestSignedUTXOTransaction(t *testing.T) {
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	c := NewGenesis(8)
	_, e = c.Mine(Address(pub), nil)
	if e != nil {
		t.Fatal(e)
	}
	utxos := c.FindUTXOs(Address(pub))
	tx := Transaction{Inputs: []TxInput{{Previous: utxos[0].Outpoint}}, Outputs: []TxOutput{{Value: 20 * Unit, Address: "btcrecipient"}}}
	if e = SignInput(&tx, 0, priv); e != nil {
		t.Fatal(e)
	}
	tx.RefreshID()
	if e = tx.Validate(c.UTXOs); e != nil {
		t.Fatal(e)
	}
	tx.Inputs[0].Signature = "00"
	if e = tx.Validate(c.UTXOs); e == nil {
		t.Fatal("tampered signature accepted")
	}
}
func TestMineAndSupply(t *testing.T) {
	c := NewGenesis(8)
	_, e := c.Mine("btcminer", nil)
	if e != nil {
		t.Fatal(e)
	}
	if c.Issued != GenesisReserve+InitialReward {
		t.Fatalf("issued %d", c.Issued)
	}
}
func TestRewardHalving(t *testing.T) {
	if Reward(0) != 3_809_532_887 {
		t.Fatalf("initial reward: %d", Reward(0))
	}
	if Reward(HalvingInterval) != 1_904_766_443 {
		t.Fatalf("first halving: %d", Reward(HalvingInterval))
	}
	if Reward(2*HalvingInterval) != 952_383_221 {
		t.Fatalf("second halving: %d", Reward(2*HalvingInterval))
	}
}

func TestNetworkIdentityAndGenesisAreStable(t *testing.T) {
	c := NewGenesis(12)
	if c.Blocks[0].NetworkID != NetworkID {
		t.Fatalf("unexpected network id: %s", c.Blocks[0].NetworkID)
	}
	if c.Blocks[0].Hash != "bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31" {
		t.Fatalf("unexpected v10 genesis hash: %s", c.Blocks[0].Hash)
	}
	if c.Issued != GenesisReserve || len(c.Blocks[0].Transactions) != 1 ||
		c.Blocks[0].Transactions[0].Outputs[0].Address != GenesisReserveAddress ||
		c.Blocks[0].Transactions[0].Outputs[0].Value != GenesisReserve {
		t.Fatal("canonical genesis reserve allocation missing")
	}
	if Symbol != "BTC" || AssetID != "btc:native" || AddressPrefix != "btc" {
		t.Fatal("native BTC identity mismatch")
	}
}

func TestOptionalEVMCommitmentPreservesLegacyBlockHash(t *testing.T) {
	chain := NewGenesis(12)
	genesis := chain.Blocks[0]
	if genesis.Hash != "bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31" {
		t.Fatalf("legacy genesis hash changed: %s", genesis.Hash)
	}
	encoded, err := json.Marshal(genesis)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "\"evm\"") {
		t.Fatal("nil EVM commitment must be omitted from legacy block encoding")
	}
	if got := blockHash(genesis); got != genesis.Hash {
		t.Fatalf("legacy block hash changed with nil EVM commitment: %s", got)
	}
}

func TestEVMCommitmentIsIncludedInBlockHash(t *testing.T) {
	chain := NewGenesis(12)
	block := chain.Blocks[0]
	legacyHash := blockHash(block)
	block.EVM = &EVMBlockCommitment{
		Version: 1, StateRoot: "state-root", TransactionsRoot: "tx-root",
		ReceiptsRoot: "receipt-root", LogsBloom: "bloom", GasUsed: 21000,
	}
	encoded, err := json.Marshal(block)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), "\"evm\"") {
		t.Fatal("non-nil EVM commitment missing from block encoding")
	}
	if got := blockHash(block); got == legacyHash {
		t.Fatal("EVM commitment must affect the block hash")
	}
}

func TestWalletHistoryShowsConfirmedAndPending(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	owner := Address(pub)
	c := NewGenesis(8)
	block, err := c.Mine(owner, nil)
	if err != nil {
		t.Fatal(err)
	}
	utxos := c.FindUTXOs(owner)
	tx := Transaction{Inputs: []TxInput{{Previous: utxos[0].Outpoint}}, Outputs: []TxOutput{{Value: 10 * Unit, Address: "btcrecipient"}, {Value: 39 * Unit, Address: owner}}}
	if err = SignInput(&tx, 0, priv); err != nil {
		t.Fatal(err)
	}
	tx.RefreshID()
	history := c.WalletHistory(owner, []Transaction{tx})
	if len(history) != 2 {
		t.Fatalf("history length=%d, want 2", len(history))
	}
	if history[0].Status != "pending" || history[0].SentSatoshi != InitialReward || history[0].ReceivedSatoshi != 39*Unit {
		t.Fatalf("unexpected pending entry: %+v", history[0])
	}
	if history[1].Status != "confirmed" || history[1].Height != block.Height || history[1].Confirmations == 0 {
		t.Fatalf("unexpected confirmed entry: %+v", history[1])
	}
}

func TestDifficultyRetargetIsBoundedAndCompounds(t *testing.T) {
	c := NewGenesis(8)
	// Construct timestamp history for two complete periods. Fast blocks should
	// increase the required leading-zero target, with at most two bits per period.
	for i := 1; i <= 29; i++ {
		c.Blocks = append(c.Blocks, Block{Height: uint64(i), Timestamp: int64(i * 10)})
	}
	if got := c.ExpectedDifficulty(20); got != 10 {
		t.Fatalf("first retarget=%d, want 10", got)
	}
	if got := c.ExpectedDifficulty(30); got != 12 {
		t.Fatalf("second retarget=%d, want 12", got)
	}
}

func TestDifficultyRetargetDoesNotUseGenesisTimestamp(t *testing.T) {
	c := NewGenesis(8)
	for i := 1; i <= 19; i++ {
		c.Blocks = append(c.Blocks, Block{Height: uint64(i), Timestamp: int64(i * 60)})
	}
	if got := c.ExpectedDifficulty(19); got != 8 {
		t.Fatalf("difficulty changed before retarget: %d", got)
	}
}

func TestChainWorkUsesDifficultyPerHeight(t *testing.T) {
	c := NewGenesis(3)
	c.Blocks = append(c.Blocks, Block{Height: 1})
	if got := c.ChainWork().Int64(); got != 8 {
		t.Fatalf("chain work=%d, want 8", got)
	}
}

func TestCoinbaseMaturityEnforcedByChain(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	owner := Address(pub)
	c := NewGenesis(8)
	if _, err = c.Mine(owner, nil); err != nil {
		t.Fatal(err)
	}
	u := c.FindUTXOs(owner)[0]
	tx := Transaction{Inputs: []TxInput{{Previous: u.Outpoint}}, Outputs: []TxOutput{{Value: u.Output.Value - 1000, Address: "btcrecipient"}}}
	if err = SignInput(&tx, 0, priv); err != nil {
		t.Fatal(err)
	}
	if err = c.ValidateTransaction(tx); err == nil {
		t.Fatal("immature coinbase spend accepted")
	}
	// Advance the candidate spend height without mining 100 proof-of-work blocks.
	for i := uint64(0); i < CoinbaseMaturity-1; i++ {
		c.Blocks = append(c.Blocks, Block{Height: uint64(len(c.Blocks)), Timestamp: int64(len(c.Blocks)) * TargetBlockSeconds})
	}
	if err = c.ValidateTransaction(tx); err != nil {
		t.Fatalf("mature coinbase spend rejected: %v", err)
	}
}

func TestCoinbaseTransactionsHaveUniqueHeightCommitments(t *testing.T) {
	c := NewGenesis(1)
	first, err := c.MineAt("btcminer", nil, 60)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.MineAt("btcminer", nil, 120)
	if err != nil {
		t.Fatal(err)
	}
	if first.Transactions[0].ID == second.Transactions[0].ID {
		t.Fatal("coinbase txids must be unique across heights")
	}
	if first.Transactions[0].CoinbaseHeight != first.Height || second.Transactions[0].CoinbaseHeight != second.Height {
		t.Fatal("coinbase height commitment missing")
	}
}

func TestAMMPoolRegistrationIsConsensusDerived(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	owner := Address(pub)
	c := NewGenesis(1)
	// Seed a mature, deterministic test UTXO so this test isolates AMM registry consensus.
	prev := Outpoint{TxID: "test-funding", Index: 0}
	c.UTXOs[Key(prev)] = UTXO{Outpoint: prev, Output: TxOutput{Value: 5 * Unit, Address: owner, AssetID: AssetID}}
	tx := Transaction{
		Inputs:    []TxInput{{Previous: prev}},
		Outputs:   []TxOutput{{Value: 5*Unit - 1000, Address: owner, AssetID: AssetID}},
		AMMAction: "pool_create", AMMPoolID: "btc-usdt-003",
		AMMAsset0: "btc:native", AMMAsset1: "usdt:issued", AMMFeeBPS: 30,
	}
	if err = SignInput(&tx, 0, priv); err != nil {
		t.Fatal(err)
	}
	tx.RefreshID()
	if _, err = c.MineAt("btcminer", []Transaction{tx}, 60); err != nil {
		t.Fatal(err)
	}
	pool, ok := c.AMMPools["btc-usdt-003"]
	if !ok || pool.Asset0 != "btc:native" || pool.Asset1 != "usdt:issued" || pool.FeeBPS != 30 || pool.TxID != tx.ID || pool.Height != 1 {
		t.Fatalf("unexpected consensus pool registration: %+v, found=%v", pool, ok)
	}
	// Replaying the canonical block history must reproduce exactly the same registry.
	rebuilt := NewGenesis(1)
	rebuilt.UTXOs[Key(prev)] = UTXO{Outpoint: prev, Output: TxOutput{Value: 5 * Unit, Address: owner, AssetID: AssetID}}
	// Replay with the same deterministic test funding state, then compare registration.
	if err := rebuilt.AddBlock(c.Blocks[1]); err != nil {
		t.Fatal(err)
	}
	if rebuilt.AMMPools[pool.ID] != pool {
		t.Fatalf("registry replay mismatch: %+v vs %+v", rebuilt.AMMPools[pool.ID], pool)
	}
}

func TestAMMMetadataMustBeCanonicalAndSigned(t *testing.T) {
	tx := Transaction{Inputs: []TxInput{{}}, Outputs: []TxOutput{{Value: 1, Address: "btcrecipient"}}, AMMAction: "pool_create", AMMPoolID: "x", AMMAsset0: "usdt:issued", AMMAsset1: "btc:native", AMMFeeBPS: 30}
	tx.RefreshID()
	if err := validateAMMMetadata(tx); err == nil {
		t.Fatal("non-canonical asset order accepted")
	}
	tx.AMMAsset0, tx.AMMAsset1 = "btc:native", "usdt:issued"
	tx.AMMFeeBPS = 1001
	if err := validateAMMMetadata(tx); err == nil {
		t.Fatal("excessive fee accepted")
	}
	tx.AMMFeeBPS = 30
	tx.AMMAction = "arbitrary_state_change"
	if err := validateAMMMetadata(tx); err == nil {
		t.Fatal("unknown AMM action accepted")
	}
}
