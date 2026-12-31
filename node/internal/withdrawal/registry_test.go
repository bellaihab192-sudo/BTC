package withdrawal

import "testing"

func TestValidateRequiresExplicitNetworkAndMatchingAsset(t *testing.T) {
	base := Request{
		Exchange: "Binance", NetworkID: "btc-native", Asset: "BTC",
		Address: "btc" + repeat("a", 64), AmountBaseUnits: "1000",
		IdempotencyKey: "withdrawal-001",
	}
	if err := Validate(base); err != nil {
		t.Fatalf("valid native request rejected: %v", err)
	}
	base.NetworkID = "btc-native-v31"
	if err := Validate(base); err != nil {
		t.Fatalf("legacy native network alias rejected: %v", err)
	}
	base.NetworkID = "ethereum-mainnet"
	if err := Validate(base); err == nil {
		t.Fatal("native BTC address must not be accepted on Ethereum")
	}
	base.NetworkID = "bitcoin-mainnet"
	if err := Validate(base); err == nil {
		t.Fatal("native BTC address must not be accepted on Bitcoin Mainnet")
	}
}

func TestValidateRejectsInvalidAndIncompleteRequests(t *testing.T) {
	r := Request{Exchange: "Binance", NetworkID: "btc-native", Asset: "BTC", Address: "btc123", AmountBaseUnits: "1", IdempotencyKey: "x"}
	if err := Validate(r); err == nil {
		t.Fatal("invalid address accepted")
	}
	r.Address = "btc" + repeat("b", 64)
	r.IdempotencyKey = ""
	if err := Validate(r); err == nil {
		t.Fatal("missing idempotency key accepted")
	}
	r.IdempotencyKey = "x"
	r.AmountBaseUnits = "0"
	if err := Validate(r); err == nil {
		t.Fatal("zero amount accepted")
	}
}

func TestNetworksNeverClaimExecutionWithoutAdapter(t *testing.T) {
	foundCanonicalNative := false
	for _, n := range Networks() {
		if n.ID == "btc-native" {
			foundCanonicalNative = true
		}
		if n.ID == "btc-native-v31" {
			t.Fatal("legacy native ID must not be advertised")
		}
		if n.ExecutionEnabled {
			t.Fatalf("network %s unexpectedly advertises execution without an adapter", n.ID)
		}
		if n.Reason == "" {
			t.Fatalf("network %s must explain disabled execution", n.ID)
		}
	}
	if !foundCanonicalNative {
		t.Fatal("canonical btc-native network ID is missing")
	}
}

func repeat(s string, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		out += s
	}
	return out
}

func TestBitcoinMainnetAddressChecksumValidation(t *testing.T) {
	valid := []string{
		"1BoatSLRHtKNngkdXEeobR76b53LETtpyT",
		"bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4",
	}
	for _, address := range valid {
		if !validBitcoinMainnetAddress(address) {
			t.Errorf("known valid Bitcoin address rejected: %s", address)
		}
	}
	invalid := []string{
		"1BoatSLRHtKNngkdXEeobR76b53LETtpyU",
		"bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kygt081",
		"tb1qexample",
	}
	for _, address := range invalid {
		if validBitcoinMainnetAddress(address) {
			t.Errorf("invalid or non-mainnet address accepted: %s", address)
		}
	}
}

func TestCreateIntentCanonicalizesBeforeIdempotencyComparison(t *testing.T) {
	dir := t.TempDir()
	base := Request{
		Exchange: "Binance", NetworkID: "btc-native-v31", Asset: "BTC",
		Address: "btc" + repeat("c", 64), AmountBaseUnits: "1000",
		IdempotencyKey: "canonical-001",
	}
	first, duplicate, err := CreateIntent(dir, base)
	if err != nil || duplicate {
		t.Fatalf("first intent: duplicate=%v err=%v", duplicate, err)
	}

	normalized := base
	normalized.Exchange = "  BINANCE "
	normalized.NetworkID = " BTC-NATIVE "
	normalized.Asset = " btc "
	normalized.Address = " " + base.Address + " "
	normalized.AmountBaseUnits = " 1000 "
	normalized.IdempotencyKey = " canonical-001 "
	second, duplicate, err := CreateIntent(dir, normalized)
	if err != nil {
		t.Fatalf("equivalent retry rejected: %v", err)
	}
	if !duplicate {
		t.Fatal("equivalent retry was not recognized as duplicate")
	}
	if first.ID != second.ID {
		t.Fatal("equivalent retry returned a different intent")
	}

	changed := normalized
	changed.AmountBaseUnits = "1001"
	if _, _, err := CreateIntent(dir, changed); err == nil {
		t.Fatal("reusing idempotency key for a different amount was accepted")
	}
}
