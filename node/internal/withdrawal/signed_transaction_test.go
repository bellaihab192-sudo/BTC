package withdrawal

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"bitcoin-core-v3/internal/core"
)

func makeSignedFixture(t *testing.T, destination string, outputsFor func(owner string) []core.TxOutput) (*core.Chain, core.Transaction, Request) {
	t.Helper()
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	owner := core.Address(pub)
	outpoint := core.Outpoint{TxID: strings.Repeat("d", 64), Index: 1}
	chain := &core.Chain{
		Blocks: []core.Block{{}},
		UTXOs: map[string]core.UTXO{
			core.Key(outpoint): {Outpoint: outpoint, Output: core.TxOutput{Value: 1000, Address: owner}},
		},
	}
	tx := core.Transaction{Inputs: []core.TxInput{{Previous: outpoint}}, Outputs: outputsFor(owner)}
	if err := core.SignInput(&tx, 0, private); err != nil { t.Fatal(err) }
	request := Request{
		Exchange: "Binance", NetworkID: "btc-native-v31", Asset: "BTC",
		Address: destination, AmountBaseUnits: "800", IdempotencyKey: "withdrawal-test-001",
	}
	return chain, tx, request
}

func TestValidateSignedTransactionBindsRecipientAmountAndFee(t *testing.T) {
	destination := "btc" + strings.Repeat("b", 64)
	chain, tx, request := makeSignedFixture(t, destination, func(owner string) []core.TxOutput {
		return []core.TxOutput{{Value: 800, Address: destination}, {Value: 190, Address: owner}}
	})
	if err := ValidateSignedTransaction(chain, tx, request, "10"); err != nil {
		t.Fatalf("valid signed withdrawal rejected: %v", err)
	}
	if err := ValidateSignedTransaction(chain, tx, request, "9"); err == nil {
		t.Fatal("fee above configured ceiling was accepted")
	}
}

func TestValidateSignedTransactionRejectsWrongRecipientAmount(t *testing.T) {
	destination := "btc" + strings.Repeat("b", 64)
	chain, tx, request := makeSignedFixture(t, destination, func(owner string) []core.TxOutput {
		return []core.TxOutput{{Value: 799, Address: destination}, {Value: 190, Address: owner}}
	})
	if err := ValidateSignedTransaction(chain, tx, request, "20"); err == nil {
		t.Fatal("recipient amount mismatch was accepted")
	}
}

func TestValidateSignedTransactionRejectsUnapprovedThirdPartyOutput(t *testing.T) {
	destination := "btc" + strings.Repeat("b", 64)
	thirdParty := "btc" + strings.Repeat("c", 64)
	chain, tx, request := makeSignedFixture(t, destination, func(owner string) []core.TxOutput {
		return []core.TxOutput{
			{Value: 800, Address: destination},
			{Value: 100, Address: owner},
			{Value: 90, Address: thirdParty},
		}
	})
	if err := ValidateSignedTransaction(chain, tx, request, "20"); err == nil {
		t.Fatal("unapproved third-party output was accepted")
	}
}

func TestValidateSignedTransactionRejectsBitcoinMainnetAndUnsupportedNetworks(t *testing.T) {
	destination := "bc1qxy2kgdygjrsqtzq2n0yrf2493p83kkfjhx0wlh"
	chain, tx, request := makeSignedFixture(t, destination, func(owner string) []core.TxOutput {
		return []core.TxOutput{{Value: 800, Address: destination}, {Value: 190, Address: owner}}
	})
	request.NetworkID = "bitcoin-mainnet"
	if err := ValidateSignedTransaction(chain, tx, request, "10"); err == nil {
		t.Fatal("Bitcoin Mainnet request was accepted by native-chain adapter")
	}
}
