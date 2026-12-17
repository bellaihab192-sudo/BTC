package p2p

import (
	"encoding/json"
	"net"
	"testing"

	"bitcoin-core-v3/internal/core"
)

func TestInboundTransactionIsDispatchedToValidator(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	got := make(chan core.Transaction, 1)
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	n.OnTransaction = func(tx core.Transaction) error { got <- tx; return nil }
	done := make(chan struct{})
	go func() { n.handle(left); close(done) }()
	tx := core.Transaction{ID: "test-id"}
	if err := json.NewEncoder(right).Encode(Message{Type: "transaction", Tx: &tx}); err != nil {
		t.Fatal(err)
	}
	select {
	case received := <-got:
		if received.ID != tx.ID {
			t.Fatalf("got %q, want %q", received.ID, tx.ID)
		}
	case <-done:
		t.Fatal("connection closed before transaction dispatch")
	}
}

func TestLongerValidBranchTriggersReorgCallback(t *testing.T) {
	local := core.NewGenesis(1)
	if _, err := local.Mine("btclocal", nil); err != nil {
		t.Fatal(err)
	}
	remote := core.NewGenesis(1)
	if _, err := remote.Mine("btcremote", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := remote.Mine("btcremote", nil); err != nil {
		t.Fatal(err)
	}

	n := New("127.0.0.1:0", local, nil)
	called := false
	n.OnReorg = func(orphaned, attached []core.Transaction) { called = true }
	n.acceptChain(remote)
	if len(local.Blocks) != 3 {
		t.Fatalf("expected adopted height 2, got %d blocks", len(local.Blocks))
	}
	if !called {
		t.Fatal("expected reorg callback")
	}
}

func TestRejectsRemoteChainWithDifferentDifficulty(t *testing.T) {
	local := core.NewGenesis(1)
	remote := core.NewGenesis(2)
	if _, err := remote.Mine("btcremote", nil); err != nil {
		t.Fatal(err)
	}
	n := New("127.0.0.1:0", local, nil)
	n.acceptChain(remote)
	if len(local.Blocks) != 1 {
		t.Fatal("accepted peer chain with incompatible difficulty")
	}
}
