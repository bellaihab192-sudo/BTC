package withdrawal

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"bitcoin-core-v3/internal/core"
)

func signedFixture(t *testing.T, outputs []core.TxOutput) (*core.Chain, core.Transaction, Request) {
	t.Helper()
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	owner := core.Address(pub)
	destination := "btc" + strings.Repeat("b", 64)
	outpoint := core.Outpoint{TxID: strings.Repeat("a", 64), Index: 0}
	chain := &core.Chain{
		Blocks: []core.Block{{}},
		UTXOs: map[string]core.UTXO{
			core.Key(outpoint): {Outpoint: outpoint, Output: core.TxOutput{Value: 1000, Address: owner}, Coinbase: false, Height: 0},
		},
	}
	tx := core.Transaction{Inputs: []core.TxInput{{Previous: outpoint}}, Outputs: outputs}
	if err := core.SignInput(&tx, 0, private); err != nil { t.Fatal(err) }
	request := Request{
		Exchange: "Binance", NetworkID: "btc-native-v31", Asset: "BTC",
		Address: destination, AmountBaseUnits: "800", IdempotencyKey: "withdrawal-test-001",
	}
	return chain, tx, request
}

func TestValidateSignedTransactionBindsRecipientAmountAndFee(t *testing.T) {
	chain, tx, request := signedFixture(t, []core.TxOutput{
		{Value: 800, Address: "btc" + strings.Repeat("b", 64)},
		{Value: 190, Address: "btc" + strings.Repeat("a", 64)},
	})
	// Replace the fixture change address with the actual input owner.
	owner := chain.UTXOs[core.Key(tx.Inputs[0].Previous)].Output.Address
	tx.Outputs[1].Address = owner
	if err := core.SignInput(&tx, 0, mustPrivateForFixture(t, tx, chain)); err == nil {
		// The fixture's key is intentionally not recoverable; this branch is not used.
	}
	// Rebuild with a correctly signed change output.
	chain, tx, request = signedFixtureWithChange(t, 800, 190, request.Address)
	if err := ValidateSignedTransaction(chain, tx, request, "10"); err != nil {
		t.Fatalf("valid signed withdrawal rejected: %v", err)
	}
	if err := ValidateSignedTransaction(chain, tx, request, "9"); err == nil {
		t.Fatal("fee above configured ceiling was accepted")
	}
}

func TestValidateSignedTransactionRejectsWrongRecipientAmountAndExtraOutput(t *testing.T) {
	destination := "btc" + strings.Repeat("b", 64)
	chain, tx, request := signedFixtureWithChange(t, 799, 190, destination)
	if err := ValidateSignedTransaction(chain, tx, request, "20"); err == nil {
		t.Fatal("recipient amount mismatch was accepted")
	}

	chain, tx, request = signedFixtureWithChange(t, 800, 100, destination)
	tx.Outputs = append(tx.Outputs, core.TxOutput{Value: 90, Address: "btc" + strings.Repeat("c", 64)})
	ownerKey := fixturePrivateKey
	if err := core.SignInput(&tx, 0, ownerKey); err != nil { t.Fatal(err) }
	if err := ValidateSignedTransaction(chain, tx, request, "20"); err == nil {
		t.Fatal("unapproved third-party output was accepted")
	}
}

var fixturePrivateKey ed25519.PrivateKey

func signedFixtureWithChange(t *testing.T, amount, change int64, destination string) (*core.Chain, core.Transaction, Request) {
	t.Helper()
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	fixturePrivateKey = private
	owner := core.Address(pub)
	outpoint := core.Outpoint{TxID: strings.Repeat("d", 64), Index: 1}
	chain := &core.Chain{
		Blocks: []core.Block{{}},
		UTXOs: map[string]core.UTXO{
			core.Key(outpoint): {Outpoint: outpoint, Output: core.TxOutput{Value: 1000, Address: owner}},
		},
	}
	tx := core.Transaction{Inputs: []core.TxInput{{Previous: outpoint}}, Outputs: []core.TxOutput{
		{Value: amount, Address: destination},
		{Value: change, Address: owner},
	}}
	if err := core.SignInput(&tx, 0, private); err != nil { t.Fatal(err) }
	request := Request{
		Exchange: "Binance", NetworkID: "btc-native-v31", Asset: "BTC",
		Address: destination, AmountBaseUnits: "800", IdempotencyKey: "withdrawal-test-002",
	}
	return chain, tx, request
}

func mustPrivateForFixture(t *testing.T, _ core.Transaction, _ *core.Chain) ed25519.PrivateKey {
	t.Helper()
	return fixturePrivateKey
}
