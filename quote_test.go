package amm

import "testing"

func TestQuoteExactInConstantProductAndDirection(t *testing.T) {
	p := Pool{ID: "btc-usd", Asset0: "btc:native", Asset1: "token:usd", Reserve0: 1_000_000, Reserve1: 2_000_000, FeeBPS: 30}
	q, err := QuoteExactIn(p, "btc:native", 10_000, 100)
	if err != nil {
		t.Fatal(err)
	}
	if q.AssetOut != "token:usd" || q.AmountOut <= 0 || q.MinimumAmountOut >= q.AmountOut || q.ExecutionAvailable {
		t.Fatalf("unexpected quote: %+v", q)
	}
	reverse, err := QuoteExactIn(p, "token:usd", 10_000, 100)
	if err != nil {
		t.Fatal(err)
	}
	if reverse.AssetOut != "btc:native" {
		t.Fatalf("wrong reverse asset: %+v", reverse)
	}
}

func TestQuoteRejectsInvalidPoolAndInputs(t *testing.T) {
	p := Pool{ID: "p", Asset0: "a:one", Asset1: "b:two", Reserve0: 1000, Reserve1: 1000, FeeBPS: 30}
	cases := []struct {
		name, asset  string
		amount, slip int64
	}{
		{"unknown asset", "c:three", 1, 0}, {"zero amount", "a:one", 0, 0},
		{"negative slippage", "a:one", 1, -1}, {"excessive slippage", "a:one", 1, 10001},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := QuoteExactIn(p, tc.asset, tc.amount, tc.slip); err == nil {
				t.Fatal("expected error")
			}
		})
	}
	p.Reserve1 = 0
	if _, err := QuoteExactIn(p, "a:one", 10, 0); err == nil {
		t.Fatal("empty reserve accepted")
	}
}

func TestQuoteHandlesLargeIntegersWithoutOverflow(t *testing.T) {
	p := Pool{ID: "large", Asset0: "a:one", Asset1: "b:two", Reserve0: int64(^uint64(0)>>1) / 2, Reserve1: int64(^uint64(0)>>1) / 2, FeeBPS: 25}
	if _, err := QuoteExactIn(p, "a:one", 1_000_000_000_000, 50); err != nil {
		t.Fatal(err)
	}
}
