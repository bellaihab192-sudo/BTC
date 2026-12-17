package p2p

import (
	"errors"
	"encoding/json"
	"net"
	"testing"
	"time"

	"bitcoin-core-v3/internal/core"
)

func TestInboundTransactionIsDispatchedToValidator(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	defer listener.Close()
	got := make(chan core.Transaction, 1)
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	n.OnTransaction = func(tx core.Transaction) error { got <- tx; return nil }
	serverDone := make(chan struct{})
	go func() { conn, err := listener.Accept(); if err == nil { n.handle(conn) }; close(serverDone) }()
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
	genesis := core.NewGenesis(1).Blocks[0].Hash
	if err := enc.Encode(Message{Type:"handshake", NetworkID:core.NetworkID, GenesisHash:genesis, Protocol:ProtocolVersion}); err != nil { t.Fatal(err) }
	var ack Message
	if err := dec.Decode(&ack); err != nil { t.Fatal(err) }
	if ack.Type != "handshake_ack" || !ack.Accepted { t.Fatalf("handshake rejected: %+v", ack) }
	tx := core.Transaction{ID:"test-id"}
	if err := enc.Encode(Message{Type:"transaction", Tx:&tx}); err != nil { t.Fatal(err) }
	select {
	case received := <-got: if received.ID != tx.ID { t.Fatalf("got %q, want %q", received.ID, tx.ID) }
	case <-serverDone:
		select { case received := <-got: if received.ID != tx.ID { t.Fatalf("got %q, want %q", received.ID, tx.ID) }; default: t.Fatal("connection closed before transaction dispatch") }
	case <-time.After(time.Second): t.Fatal("timed out waiting for transaction dispatch")
	}
	// The peer ACK must be emitted only after the validator/persistence callback
	// has returned successfully.
	if err := dec.Decode(&ack); err != nil { t.Fatalf("missing transaction acknowledgement: %v", err) }
	if ack.Type != "transaction_ack" || !ack.Accepted { t.Fatalf("expected accepted transaction ACK, got %+v", ack) }
}

func TestInboundTransactionRejectsWhenMempoolPersistenceFails(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	defer listener.Close()
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	n.OnTransaction = func(core.Transaction) error { return errors.New("mempool persistence failed") }
	go func() { conn, err := listener.Accept(); if err == nil { n.handle(conn) } }()
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
	genesis := core.NewGenesis(1).Blocks[0].Hash
	if err := enc.Encode(Message{Type:"handshake", NetworkID:core.NetworkID, GenesisHash:genesis, Protocol:ProtocolVersion}); err != nil { t.Fatal(err) }
	var ack Message
	if err := dec.Decode(&ack); err != nil { t.Fatal(err) }
	if ack.Type != "handshake_ack" || !ack.Accepted { t.Fatalf("handshake rejected: %+v", ack) }
	tx := core.Transaction{ID:"persistence-failure-tx"}
	if err := enc.Encode(Message{Type:"transaction", Tx:&tx}); err != nil { t.Fatal(err) }
	ack = Message{} // Decode omits false Accepted fields; clear the handshake ACK first.
	if err := dec.Decode(&ack); err != nil { t.Fatalf("missing transaction acknowledgement: %v", err) }
	if ack.Type != "transaction_ack" || ack.Accepted || ack.Reason != "mempool persistence failed" {
		t.Fatalf("peer must reject transaction when persistence fails, got %+v", ack)
	}
}
func TestLongerValidBranchTriggersReorgCallback(t *testing.T) {
	local := core.NewGenesis(1)
	if _, err := local.Mine("btclocal", nil); err != nil { t.Fatal(err) }
	remote := core.NewGenesis(1)
	if _, err := remote.Mine("btcremote", nil); err != nil { t.Fatal(err) }
	if _, err := remote.Mine("btcremote", nil); err != nil { t.Fatal(err) }
	n := New("127.0.0.1:0", local, nil)
	called := false
	n.OnReorg = func(orphaned, attached []core.Transaction) { called = true }
	if err := n.acceptChain(remote); err != nil { t.Fatalf("valid heavier chain rejected: %v", err) }
	if len(local.Blocks) != 3 { t.Fatalf("expected adopted height 2, got %d blocks", len(local.Blocks)) }
	if !called { t.Fatal("expected reorg callback") }
}
func TestRejectsRemoteChainWithDifferentDifficulty(t *testing.T) {
	local, remote := core.NewGenesis(1), core.NewGenesis(2)
	if _, err := remote.Mine("btcremote", nil); err != nil { t.Fatal(err) }
	n := New("127.0.0.1:0", local, nil)
	if err := n.acceptChain(remote); err == nil { t.Fatal("expected incompatible difficulty to be reported") }
	if len(local.Blocks) != 1 { t.Fatal("accepted peer chain with incompatible difficulty") }
}
func TestSyncDoesNotRegisterPeerWhenItsChainIsRejected(t *testing.T) {
	local, remote := core.NewGenesis(1), core.NewGenesis(2)
	if _, err := remote.Mine("btcremote", nil); err != nil { t.Fatal(err) }
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	defer listener.Close()
	go func() {
		conn, err := listener.Accept(); if err != nil { return }; defer conn.Close()
		dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
		var hello Message; if dec.Decode(&hello) != nil { return }
		_ = enc.Encode(Message{Type:"handshake_ack", NetworkID:core.NetworkID, GenesisHash:core.NewGenesis(1).Blocks[0].Hash, Protocol:ProtocolVersion, Accepted:true})
		var request Message; if dec.Decode(&request) != nil || request.Type != "getchain" { return }
		_ = enc.Encode(Message{Type:"chain", Chain:remote})
	}()
	n := New("127.0.0.1:0", local, nil)
	if err := n.Sync(listener.Addr().String()); err == nil { t.Fatal("expected Sync to report rejected peer chain") }
	if n.Peers[listener.Addr().String()] { t.Fatal("rejected peer was incorrectly registered") }
}
func TestSyncRegistersPeerWhenItsChainIsValid(t *testing.T) {
	local := core.NewGenesis(1)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	defer listener.Close()
	go func() {
		conn, err := listener.Accept(); if err != nil { return }; defer conn.Close()
		dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
		var hello Message; if dec.Decode(&hello) != nil { return }
		_ = enc.Encode(Message{Type:"handshake_ack", NetworkID:core.NetworkID, GenesisHash:core.NewGenesis(1).Blocks[0].Hash, Protocol:ProtocolVersion, Accepted:true})
		var request Message; if dec.Decode(&request) != nil || request.Type != "getchain" { return }
		_ = enc.Encode(Message{Type:"chain", Chain:local})
	}()
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	if err := n.Sync(listener.Addr().String()); err != nil { t.Fatalf("valid peer sync failed: %v", err) }
	if !n.Peers[listener.Addr().String()] { t.Fatal("valid peer was not registered") }
}
func TestSyncRejectsPeerWithWrongNetworkHandshake(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	defer listener.Close()
	go func() {
		conn, err := listener.Accept(); if err != nil { return }; defer conn.Close()
		var hello Message; if json.NewDecoder(conn).Decode(&hello) != nil { return }
		_ = json.NewEncoder(conn).Encode(Message{Type:"handshake_ack", NetworkID:"wrong-network", GenesisHash:core.NewGenesis(1).Blocks[0].Hash, Protocol:ProtocolVersion, Accepted:true})
	}()
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	if err := n.Sync(listener.Addr().String()); err == nil { t.Fatal("expected wrong-network handshake to be rejected") }
	if n.Peers[listener.Addr().String()] { t.Fatal("wrong-network peer was registered") }
}
func TestUnauthenticatedPeerCannotRequestChain(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close(); defer right.Close()
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	done := make(chan struct{})
	go func() { n.handle(left); close(done) }()
	if err := json.NewEncoder(right).Encode(Message{Type:"getchain"}); err != nil { t.Fatal(err) }
	var response Message
	if err := json.NewDecoder(right).Decode(&response); err != nil { t.Fatal(err) }
	if response.Type != "error" || response.Reason != "handshake required" { t.Fatalf("unexpected unauthenticated response: %+v", response) }
	<-done
}
func TestUnauthenticatedPeerCannotSubmitChain(t *testing.T) {
	local, remote := core.NewGenesis(1), core.NewGenesis(1)
	if _, err := remote.Mine("btcremote", nil); err != nil { t.Fatal(err) }
	left, right := net.Pipe()
	defer left.Close(); defer right.Close()
	n := New("127.0.0.1:0", local, nil)
	done := make(chan struct{})
	go func() { n.handle(left); close(done) }()
	if err := json.NewEncoder(right).Encode(Message{Type:"chain", Chain:remote}); err != nil { t.Fatal(err) }
	var response Message
	if err := json.NewDecoder(right).Decode(&response); err != nil { t.Fatal(err) }
	if response.Type != "error" || response.Reason != "handshake required" { t.Fatalf("unexpected unauthenticated response: %+v", response) }
	<-done
	if len(local.Blocks) != 1 { t.Fatalf("unauthenticated peer changed local chain: got %d blocks", len(local.Blocks)) }
}

func TestSyncRetriesAfterTransientConnectionReset(t *testing.T) {
	local := core.NewGenesis(1)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	defer listener.Close()
	accepted := make(chan struct{}, 2)
	go func() {
		for attempt := 0; attempt < 2; attempt++ {
			conn, err := listener.Accept()
			if err != nil { return }
			accepted <- struct{}{}
			if attempt == 0 { _ = conn.Close(); continue }
			dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
			var hello Message
			if dec.Decode(&hello) != nil { _ = conn.Close(); return }
			genesis := core.NewGenesis(1).Blocks[0].Hash
			_ = enc.Encode(Message{Type:"handshake_ack", NetworkID:core.NetworkID, GenesisHash:genesis, Protocol:ProtocolVersion, Accepted:true})
			var request Message
			if dec.Decode(&request) != nil || request.Type != "getchain" { _ = conn.Close(); return }
			_ = enc.Encode(Message{Type:"chain", Chain:local})
			_ = conn.Close()
			return
		}
	}()
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	if err := n.Sync(listener.Addr().String()); err != nil { t.Fatalf("sync did not recover after transient reset: %v", err) }
	if !n.Peers[listener.Addr().String()] { t.Fatal("recovered peer was not registered") }
	if len(accepted) != 2 { t.Fatalf("expected two connection attempts, got %d", len(accepted)) }
}


func TestInboundTransactionValidatorRejectionIsAcknowledged(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()

	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	n.OnTransaction = func(tx core.Transaction) error {
		if tx.ID != "rejected-tx" {
			t.Fatalf("validator received unexpected transaction %q", tx.ID)
		}
		return errors.New("transaction rejected by test validator")
	}
	done := make(chan struct{})
	go func() {
		n.handle(left)
		close(done)
	}()

	enc, dec := json.NewEncoder(right), json.NewDecoder(right)
	genesis := core.NewGenesis(1).Blocks[0].Hash
	if err := enc.Encode(Message{Type: "handshake", NetworkID: core.NetworkID, GenesisHash: genesis, Protocol: ProtocolVersion}); err != nil {
		t.Fatal(err)
	}
	var handshake Message
	if err := dec.Decode(&handshake); err != nil {
		t.Fatal(err)
	}
	if handshake.Type != "handshake_ack" || !handshake.Accepted {
		t.Fatalf("handshake rejected unexpectedly: %+v", handshake)
	}
	tx := core.Transaction{ID: "rejected-tx"}
	if err := enc.Encode(Message{Type: "transaction", Tx: &tx}); err != nil {
		t.Fatal(err)
	}
	var ack Message
	if err := dec.Decode(&ack); err != nil {
		t.Fatal(err)
	}
	if ack.Type != "transaction_ack" || ack.Accepted || ack.Reason != "transaction rejected by test validator" {
		t.Fatalf("expected explicit transaction rejection, got %+v", ack)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("transaction handler did not finish after rejection")
	}
}

func TestInboundTransactionWithoutValidatorIsRejected(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()

	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	done := make(chan struct{})
	go func() {
		n.handle(left)
		close(done)
	}()

	enc, dec := json.NewEncoder(right), json.NewDecoder(right)
	genesis := core.NewGenesis(1).Blocks[0].Hash
	if err := enc.Encode(Message{Type: "handshake", NetworkID: core.NetworkID, GenesisHash: genesis, Protocol: ProtocolVersion}); err != nil {
		t.Fatal(err)
	}
	var handshake Message
	if err := dec.Decode(&handshake); err != nil {
		t.Fatal(err)
	}
	if handshake.Type != "handshake_ack" || !handshake.Accepted {
		t.Fatalf("handshake rejected unexpectedly: %+v", handshake)
	}
	tx := core.Transaction{ID: "no-validator-tx"}
	if err := enc.Encode(Message{Type: "transaction", Tx: &tx}); err != nil {
		t.Fatal(err)
	}
	var ack Message
	if err := dec.Decode(&ack); err != nil {
		t.Fatal(err)
	}
	if ack.Type != "transaction_ack" || ack.Accepted || ack.Reason != "transaction validator is not configured" {
		t.Fatalf("expected missing-validator rejection, got %+v", ack)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("transaction handler did not finish after missing-validator rejection")
	}
}


func TestReorgReplacesEveryConsensusDerivedIndexInPlace(t *testing.T) {
	local := core.NewGenesis(1)
	// Seed deliberately stale derived indexes that must not survive adoption.
	local.AMMPools = map[string]core.AMMPoolRegistration{
		"stale-pool": {ID: "stale-pool", Asset0: "btc:native", Asset1: "token:stale"},
	}
	local.AMMFeeAccrued = map[string]int64{"stale-pool|btc:native": 123}
	local.AMMFeeClaims = map[string]int64{"stale-pool|btc:native": 45}
	local.AMMFeeRemainder = map[string]int64{"stale-pool|btc:native": 6}

	originalPointer := local
	remote := core.NewGenesis(1)
	if _, err := remote.Mine("btcremote", nil); err != nil { t.Fatal(err) }
	if _, err := remote.Mine("btcremote", nil); err != nil { t.Fatal(err) }

	n := New("127.0.0.1:0", local, nil)
	if err := n.acceptChain(remote); err != nil { t.Fatalf("valid heavier chain rejected: %v", err) }
	if n.Chain != originalPointer { t.Fatal("reorg replaced the Chain pointer and detached existing node references") }
	if len(local.Blocks) != 3 { t.Fatalf("expected adopted height 2, got %d blocks", len(local.Blocks)) }
	if len(local.AMMPools) != 0 || len(local.AMMFeeAccrued) != 0 ||
		len(local.AMMFeeClaims) != 0 || len(local.AMMFeeRemainder) != 0 {
		t.Fatalf("stale consensus-derived AMM indexes survived reorg: pools=%v accrued=%v claims=%v remainder=%v",
			local.AMMPools, local.AMMFeeAccrued, local.AMMFeeClaims, local.AMMFeeRemainder)
	}
}


func TestBroadcastTransactionReportsNoPeerAsUnconfirmed(t *testing.T) {
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	result := n.BroadcastTransaction(core.Transaction{ID: "local-only-tx"})
	if result.TotalPeers != 0 || result.AcceptedPeers != 0 {
		t.Fatalf("expected no peer acknowledgements, got %+v", result)
	}
	if len(result.FailedPeers) != 1 || result.FailedPeers[0] != "no_connected_peers" {
		t.Fatalf("expected explicit no-peer warning, got %+v", result)
	}
}
