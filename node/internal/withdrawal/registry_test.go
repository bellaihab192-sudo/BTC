package withdrawal

import "testing"

func TestValidateRequiresExplicitNetworkAndMatchingAsset(t *testing.T) {
	base := Request{Exchange:"Binance", NetworkID:"btc-native-v31", Asset:"BTC", Address:"btc"+repeat("a",64), AmountBaseUnits:1000, IdempotencyKey:"withdrawal-001"}
	if err:=Validate(base); err!=nil { t.Fatalf("valid native request rejected: %v",err) }
	base.NetworkID="ethereum-mainnet"
	if err:=Validate(base); err==nil { t.Fatal("native BTC address must not be accepted on Ethereum") }
	base.NetworkID="bitcoin-mainnet"
	if err:=Validate(base); err==nil { t.Fatal("native BTC address must not be accepted on Bitcoin Mainnet") }
}

func TestValidateRejectsInvalidAndIncompleteRequests(t *testing.T) {
	r:=Request{Exchange:"Binance",NetworkID:"btc-native-v31",Asset:"BTC",Address:"btc123",AmountBaseUnits:1,IdempotencyKey:"x"}
	if err:=Validate(r); err==nil { t.Fatal("invalid address accepted") }
	r.Address="btc"+repeat("b",64); r.IdempotencyKey=""
	if err:=Validate(r); err==nil { t.Fatal("missing idempotency key accepted") }
	r.IdempotencyKey="x"; r.AmountBaseUnits=0
	if err:=Validate(r); err==nil { t.Fatal("zero amount accepted") }
}

func TestNetworksNeverClaimExecutionWithoutAdapter(t *testing.T) {
	for _, n:=range Networks() {
		if n.ExecutionEnabled { t.Fatalf("network %s unexpectedly advertises execution without an adapter",n.ID) }
		if n.Reason=="" { t.Fatalf("network %s must explain disabled execution",n.ID) }
	}
}

func repeat(s string,n int) string { out:=""; for i:=0;i<n;i++ { out+=s }; return out }
