package amm

import "testing"

func TestEngineLiquiditySwapAndWithdrawal(t *testing.T) {
	e := NewEngine()
	added, err := e.AddLiquidity("btc-usd", "btc:native", "token:usd", "alice", 1_000_000, 2_000_000, 30, 1)
	if err != nil {
		t.Fatal(err)
	}
	if added.Shares != 1_414_213 {
		t.Fatalf("initial shares=%d", added.Shares)
	}
	if _, err = e.AddLiquidity("btc-usd", "btc:native", "token:usd", "bob", 100_000, 200_000, 30, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = e.AddLiquidity("btc-usd", "btc:native", "token:usd", "mallory", 100_000, 100_000, 30, 1); err == nil {
		t.Fatal("non-proportional deposit accepted")
	}
	swapped, err := e.SwapExactIn("btc-usd", "trader", "btc:native", 10_000, 1)
	if err != nil {
		t.Fatal(err)
	}
	if swapped.AssetOut != "token:usd" || swapped.AmountOut <= 0 || swapped.FeeAmount <= 0 {
		t.Fatalf("bad swap: %+v", swapped)
	}
	before, ok := e.Snapshot("btc-usd")
	if !ok {
		t.Fatal("pool missing")
	}
	withdrawn, err := e.RemoveLiquidity("btc-usd", "alice", added.Shares, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if withdrawn.Shares != -added.Shares || withdrawn.Amount0 <= 0 || withdrawn.Amount1 <= 0 {
		t.Fatalf("bad withdrawal: %+v", withdrawn)
	}
	after, _ := e.Snapshot("btc-usd")
	if after.TotalShares >= before.TotalShares || after.Reserve0 >= before.Reserve0 || after.Reserve1 >= before.Reserve1 {
		t.Fatal("withdrawal did not reduce pool state")
	}
}

func TestEngineOperationsAreAtomicOnFailure(t *testing.T) {
	e := NewEngine()
	if _, err := e.AddLiquidity("p", "a:one", "b:two", "alice", 1000, 1000, 30, 1); err != nil {
		t.Fatal(err)
	}
	before, _ := e.Snapshot("p")
	if _, err := e.SwapExactIn("p", "trader", "a:one", 10, 1000); err == nil {
		t.Fatal("minimum output violation accepted")
	}
	after, _ := e.Snapshot("p")
	if before.Reserve0 != after.Reserve0 || before.Reserve1 != after.Reserve1 {
		t.Fatal("failed swap mutated reserves")
	}
	if _, err := e.RemoveLiquidity("p", "nobody", 1, 0, 0); err == nil {
		t.Fatal("unowned LP shares withdrawn")
	}
}

func TestEngineRejectsPoolConfigurationMismatch(t *testing.T) {
	e := NewEngine()
	if _, err := e.AddLiquidity("p", "a:one", "b:two", "alice", 100, 100, 30, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.AddLiquidity("p", "b:two", "a:one", "bob", 100, 100, 30, 1); err == nil {
		t.Fatal("asset order mutation accepted")
	}
}

func TestEngineTransferSharesAndAudit(t *testing.T) {
	e := NewEngine()
	added, err := e.AddLiquidity("p", "a:one", "b:two", "alice", 10000, 20000, 30, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Audit("p"); err != nil {
		t.Fatal(err)
	}
	if err := e.TransferShares("p", "alice", "bob", added.Shares/3); err != nil {
		t.Fatal(err)
	}
	p, _ := e.Snapshot("p")
	if p.LPBalances["bob"] != added.Shares/3 || p.LPBalances["alice"] != added.Shares-added.Shares/3 {
		t.Fatalf("unexpected balances: %+v", p.LPBalances)
	}
	if p.TotalShares != added.Shares {
		t.Fatal("transfer changed total share supply")
	}
	if err := e.Audit("p"); err != nil {
		t.Fatal(err)
	}
	if err := e.TransferShares("p", "bob", "carol", added.Shares); err == nil {
		t.Fatal("overspend accepted")
	}
	if err := e.TransferShares("p", "alice", "alice", 1); err == nil {
		t.Fatal("self-transfer accepted")
	}
	if err := e.Audit("p"); err != nil {
		t.Fatal(err)
	}
}
