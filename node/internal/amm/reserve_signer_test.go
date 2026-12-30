package amm

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bitcoin-core-v3/internal/core"
)

func TestRemoteReserveSignerSignsOnlyCanonicalReserveInput(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	owner := core.Address(pub)
	outpoint := core.Outpoint{TxID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Index: 0}
	utxos := map[string]core.UTXO{
		core.Key(outpoint): {
			Outpoint: outpoint,
			Output: core.TxOutput{Value: 1000, Address: owner, AssetID: core.AssetID, AMMReservePoolID: "native-btc-bnb"},
		},
	}
	unsigned := core.Transaction{
		Inputs: []core.TxInput{{Previous: outpoint}},
		Outputs: []core.TxOutput{{Value: 1000, Address: owner, AssetID: core.AssetID, AMMReservePoolID: "native-btc-bnb"}},
		AMMAction: "pool_swap",
		AMMPoolID: "native-btc-bnb",
	}
	unsigned.RefreshID()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != ReserveSignerPath { t.Errorf("unexpected path: %s", r.URL.Path) }
		if r.Header.Get("Authorization") != "Bearer test-secret" { t.Error("missing bearer auth") }
		var req ReserveSignRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil { t.Fatal(err) }
		if req.NetworkID != core.NetworkID || req.PoolID != "native-btc-bnb" || len(req.Indexes) != 1 || req.Indexes[0] != 0 {
			t.Errorf("unexpected signer scope: %+v", req)
		}
		signed := req.Tx
		if err := core.SignInput(&signed, 0, priv); err != nil { t.Fatal(err) }
		signed.RefreshID()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]core.Transaction{"transaction": signed})
	}))
	defer server.Close()

	signer := &RemoteReserveSigner{Endpoint: server.URL, BearerToken: "test-secret", OwnerAddress: owner}
	signed, err := signer.SignReserveInputs(context.Background(), "native-btc-bnb", unsigned, utxos)
	if err != nil { t.Fatal(err) }
	if err := signed.Validate(utxos); err != nil { t.Fatalf("returned transaction does not validate: %v", err) }
}

func TestVerifySignedReserveTransactionRejectsOutputMutation(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	owner := core.Address(pub)
	outpoint := core.Outpoint{TxID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Index: 1}
	utxos := map[string]core.UTXO{core.Key(outpoint): {
		Outpoint: outpoint,
		Output: core.TxOutput{Value: 1000, Address: owner, AssetID: core.AssetID, AMMReservePoolID: "pool-a"},
	}}
	unsigned := core.Transaction{
		Inputs: []core.TxInput{{Previous: outpoint}},
		Outputs: []core.TxOutput{{Value: 1000, Address: owner, AssetID: core.AssetID, AMMReservePoolID: "pool-a"}},
		AMMAction: "pool_swap", AMMPoolID: "pool-a",
	}
	unsigned.RefreshID()
	signed := unsigned
	if err := core.SignInput(&signed, 0, priv); err != nil { t.Fatal(err) }
	signed.Outputs = []core.TxOutput{{Value: 999, Address: owner, AssetID: core.AssetID, AMMReservePoolID: "pool-a"}}
	signed.RefreshID()
	if err := verifySignedReserveTransaction(unsigned, signed, "pool-a", []int{0}, owner, utxos); err == nil {
		t.Fatal("expected signer output mutation to be rejected")
	}
}
