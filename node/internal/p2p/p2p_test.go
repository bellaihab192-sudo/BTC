package p2p

import (
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"

	"bitcoin-core-v3/internal/core"
)

func TestInboundTransactionIsDispatchedToValidator(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	got := make(chan core.Transaction, 1)
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	n.OnTransaction = func(tx core.Transaction) error { got <- tx; return nil }
	serverDone := make(chan struct{})
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			n.handle(conn)
		}
		close(serverDone)
	}()
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
	genesis := core.NewGenesis(1).Blocks[0].Hash
	if err := enc.Encode(Message{Type: "handshake", NetworkID: core.NetworkID, GenesisHash: genesis, Protocol: ProtocolVersion}); err != nil {
		t.Fatal(err)
	}
	var ack Message
	if err := dec.Decode(&ack); err != nil {
		t.Fatal(err)
	}
	if ack.Type != "handshake_ack" || !ack.Accepted {
		t.Fatalf("handshake rejected: %+v", ack)
	}
	tx := core.Transaction{ID: "test-id"}
	if err := enc.Encode(Message{Type: "transaction", Tx: &tx}); err != nil {
		t.Fatal(err)
	}
	var txAck Message
	if err := dec.Decode(&txAck); err != nil {
		t.Fatalf("transaction acknowledgement missing: %v", err)
	}
	if txAck.Type != "transaction_ack" || !txAck.Accepted {
		t.Fatalf("transaction was not acknowledged: %+v", txAck)
	}
	select {
	case received := <-got:
		if received.ID != tx.ID {
			t.Fatalf("got %q, want %q", received.ID, tx.ID)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for transaction dispatch")
	}
}
func TestInboundTransactionRejectionIsAcknowledged(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	n.OnTransaction = func(core.Transaction) error { return errors.New("invalid transaction") }
	done := make(chan struct{})
	go func() { n.handle(left); close(done) }()
	enc, dec := json.NewEncoder(right), json.NewDecoder(right)
	genesis := core.NewGenesis(1).Blocks[0].Hash
	if err := enc.Encode(Message{Type:"handshake", NetworkID:core.NetworkID, GenesisHash:genesis, Protocol:ProtocolVersion}); err != nil { t.Fatal(err) }
	var handshake Message
	if err := dec.Decode(&handshake); err != nil || !handshake.Accepted { t.Fatalf("handshake failed: %+v %v", handshake, err) }
	if err := enc.Encode(Message{Type:"transaction", Tx:&core.Transaction{ID:"bad"}}); err != nil { t.Fatal(err) }
	var ack Message
	if err := dec.Decode(&ack); err != nil { t.Fatal(err) }
	if ack.Type != "transaction_ack" || ack.Accepted || ack.Reason != "invalid transaction" {
		t.Fatalf("expected explicit rejection acknowledgement, got %+v", ack)
	}
	<-done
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
	if err := n.acceptChain(remote); err != nil {
		t.Fatalf("valid heavier chain rejected: %v", err)
	}
	if len(local.Blocks) != 3 {
		t.Fatalf("expected adopted height 2, got %d blocks", len(local.Blocks))
	}
	if !called {
		t.Fatal("expected reorg callback")
	}
}
func TestRejectsRemoteChainWithDifferentDifficulty(t *testing.T) {
	local, remote := core.NewGenesis(1), core.NewGenesis(2)
	if _, err := remote.Mine("btcremote", nil); err != nil {
		t.Fatal(err)
	}
	n := New("127.0.0.1:0", local, nil)
	if err := n.acceptChain(remote); err == nil {
		t.Fatal("expected incompatible difficulty to be reported")
	}
	if len(local.Blocks) != 1 {
		t.Fatal("accepted peer chain with incompatible difficulty")
	}
}
func TestSyncDoesNotRegisterPeerWhenItsChainIsRejected(t *testing.T) {
	local, remote := core.NewGenesis(1), core.NewGenesis(2)
	if _, err := remote.Mine("btcremote", nil); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
		var hello Message
		if dec.Decode(&hello) != nil {
			return
		}
		_ = enc.Encode(Message{Type: "handshake_ack", NetworkID: core.NetworkID, GenesisHash: core.NewGenesis(1).Blocks[0].Hash, Protocol: ProtocolVersion, Accepted: true})
		var request Message
		if dec.Decode(&request) != nil || request.Type != "getchain" {
			return
		}
		_ = enc.Encode(Message{Type: "chain", Chain: remote})
	}()
	n := New("127.0.0.1:0", local, nil)
	if err := n.Sync(listener.Addr().String()); err == nil {
		t.Fatal("expected Sync to report rejected peer chain")
	}
	peerAddr := listener.Addr().String()
	if n.Peers[peerAddr] {
		t.Fatal("rejected peer was incorrectly registered")
	}
	if _, ok := n.PeerLastSeen[peerAddr]; ok {
		t.Fatal("rejected peer incorrectly refreshed last-seen timestamp")
	}
}
func TestStatusReportsCanonicalTipAndKnownPeers(t *testing.T) {
	chain := core.NewGenesis(1)
	n := New("127.0.0.1:0", chain, nil)
	n.AddPeer("127.0.0.1:18338")
	status := n.Status()
	if status.NetworkID != core.NetworkID || status.GenesisHash != chain.Blocks[0].Hash {
		t.Fatalf("status identity mismatch: %+v", status)
	}
	if status.Height != 0 || status.TipHash != chain.Blocks[0].Hash {
		t.Fatalf("status tip mismatch: %+v", status)
	}
	if status.PeerCount != 1 || len(status.Peers) != 1 || status.Peers[0] != "127.0.0.1:18338" {
		t.Fatalf("status peers mismatch: %+v", status)
	}
}

func TestMaintainPeerRetriesSyncAfterStartup(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	addr := probe.Addr().String()
	_ = probe.Close()

	remote := New(addr, core.NewGenesis(1), nil)
	if err := remote.Listen(); err != nil { t.Fatal(err) }
	local := New("127.0.0.1:0", core.NewGenesis(1), nil)
	local.MaintainPeer(addr, 10*time.Millisecond)

	deadline := time.After(2 * time.Second)
	for {
		if local.Status().PeerCount == 1 { break }
		select {
		case <-deadline: t.Fatal("periodic peer maintenance did not establish authenticated sync")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestSyncRegistersPeerWhenItsChainIsValid(t *testing.T) {
	local := core.NewGenesis(1)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
		var hello Message
		if dec.Decode(&hello) != nil {
			return
		}
		_ = enc.Encode(Message{Type: "handshake_ack", NetworkID: core.NetworkID, GenesisHash: core.NewGenesis(1).Blocks[0].Hash, Protocol: ProtocolVersion, Accepted: true})
		var request Message
		if dec.Decode(&request) != nil || request.Type != "getchain" {
			return
		}
		_ = enc.Encode(Message{Type: "chain", Chain: local})
	}()
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	if err := n.Sync(listener.Addr().String()); err != nil {
		t.Fatalf("valid peer sync failed: %v", err)
	}
	peerAddr := listener.Addr().String()
	if !n.Peers[peerAddr] {
		t.Fatal("valid peer was not registered")
	}
	if _, ok := n.PeerLastSeen[peerAddr]; !ok {
		t.Fatal("successful authenticated sync did not record peer last-seen timestamp")
	}
	status := n.Status()
	if status.ActivePeerCount != 1 {
		t.Fatalf("expected one recently reachable peer after successful sync, got %+v", status)
	}
	if status.SynchronizedPeerCount != 1 {
		t.Fatalf("expected one peer with a matching canonical tip after successful sync, got %+v", status)
	}
}
func TestSyncRejectsPeerWithWrongNetworkHandshake(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var hello Message
		if json.NewDecoder(conn).Decode(&hello) != nil {
			return
		}
		_ = json.NewEncoder(conn).Encode(Message{Type: "handshake_ack", NetworkID: "wrong-network", GenesisHash: core.NewGenesis(1).Blocks[0].Hash, Protocol: ProtocolVersion, Accepted: true})
	}()
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	if err := n.Sync(listener.Addr().String()); err == nil {
		t.Fatal("expected wrong-network handshake to be rejected")
	}
	if n.Peers[listener.Addr().String()] {
		t.Fatal("wrong-network peer was registered")
	}
}
func TestUnauthenticatedPeerCannotRequestChain(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	done := make(chan struct{})
	go func() { n.handle(left); close(done) }()
	if err := json.NewEncoder(right).Encode(Message{Type: "getchain"}); err != nil {
		t.Fatal(err)
	}
	var response Message
	if err := json.NewDecoder(right).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if response.Type != "error" || response.Reason != "handshake required" {
		t.Fatalf("unexpected unauthenticated response: %+v", response)
	}
	<-done
}
func TestUnauthenticatedPeerCannotSubmitChain(t *testing.T) {
	local, remote := core.NewGenesis(1), core.NewGenesis(1)
	if _, err := remote.Mine("btcremote", nil); err != nil {
		t.Fatal(err)
	}
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	n := New("127.0.0.1:0", local, nil)
	done := make(chan struct{})
	go func() { n.handle(left); close(done) }()
	if err := json.NewEncoder(right).Encode(Message{Type: "chain", Chain: remote}); err != nil {
		t.Fatal(err)
	}
	var response Message
	if err := json.NewDecoder(right).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if response.Type != "error" || response.Reason != "handshake required" {
		t.Fatalf("unexpected unauthenticated response: %+v", response)
	}
	<-done
	if len(local.Blocks) != 1 {
		t.Fatalf("unauthenticated peer changed local chain: got %d blocks", len(local.Blocks))
	}
}

func TestSyncRetriesAfterTransientConnectionReset(t *testing.T) {
	local := core.NewGenesis(1)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan struct{}, 2)
	go func() {
		for attempt := 0; attempt < 2; attempt++ {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			accepted <- struct{}{}
			if attempt == 0 {
				_ = conn.Close()
				continue
			}
			dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
			var hello Message
			if dec.Decode(&hello) != nil {
				_ = conn.Close()
				return
			}
			genesis := core.NewGenesis(1).Blocks[0].Hash
			_ = enc.Encode(Message{Type: "handshake_ack", NetworkID: core.NetworkID, GenesisHash: genesis, Protocol: ProtocolVersion, Accepted: true})
			var request Message
			if dec.Decode(&request) != nil || request.Type != "getchain" {
				_ = conn.Close()
				return
			}
			_ = enc.Encode(Message{Type: "chain", Chain: local})
			_ = conn.Close()
			return
		}
	}()
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	if err := n.Sync(listener.Addr().String()); err != nil {
		t.Fatalf("sync did not recover after transient reset: %v", err)
	}
	if !n.Peers[listener.Addr().String()] {
		t.Fatal("recovered peer was not registered")
	}
	if len(accepted) != 2 {
		t.Fatalf("expected two connection attempts, got %d", len(accepted))
	}
}

func TestAdoptCanonicalStateCopiesEveryConsensusDerivedField(t *testing.T) {
	dst := core.NewGenesis(1)
	candidate := core.NewGenesis(2)
	candidate.AMMPools = map[string]core.AMMPoolRegistration{
		"pool-1": {ID: "pool-1", Asset0: "btc:native", Asset1: "token:usd", FeeBPS: 30, TxID: "tx-1", Height: 7},
	}
	candidate.AMMFeeAccrued = map[string]int64{"pool-1|btc:native": 123}
	candidate.AMMFeeClaims = map[string]int64{"pool-1|btc:native|btc-owner": 100}
	candidate.AMMFeeRemainder = map[string]int64{"pool-1|btc:native": 23}
	candidate.Issued = 987654
	candidate.Difficulty = 2

	adoptCanonicalState(dst, candidate)

	if dst.Difficulty != candidate.Difficulty || dst.Issued != candidate.Issued {
		t.Fatalf("scalar consensus state not adopted: difficulty=%d issued=%d", dst.Difficulty, dst.Issued)
	}
	if got := dst.AMMPools["pool-1"]; got != candidate.AMMPools["pool-1"] {
		t.Fatalf("AMM registry not adopted: got %+v", got)
	}
	if dst.AMMFeeAccrued["pool-1|btc:native"] != 123 ||
		dst.AMMFeeClaims["pool-1|btc:native|btc-owner"] != 100 ||
		dst.AMMFeeRemainder["pool-1|btc:native"] != 23 {
		t.Fatal("AMM fee ledgers were not adopted")
	}
	if len(dst.Blocks) != len(candidate.Blocks) || len(dst.UTXOs) != len(candidate.UTXOs) {
		t.Fatal("canonical blocks or UTXOs were not adopted")
	}
}


func TestTwoNodesRegisterAndRelayTransactionsBothWays(t *testing.T) {
	start := func(n *Node) (string, func()) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil { t.Fatal(err) }
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				conn, err := ln.Accept()
				if err != nil { return }
				go n.handle(conn)
			}
		}()
		return ln.Addr().String(), func() { _ = ln.Close(); <-done }
	}
	receivedA := make(chan core.Transaction, 1)
	receivedB := make(chan core.Transaction, 1)
	a := New("127.0.0.1:0", core.NewGenesis(1), nil)
	b := New("127.0.0.1:0", core.NewGenesis(1), nil)
	a.OnTransaction = func(tx core.Transaction) error { receivedA <- tx; return nil }
	b.OnTransaction = func(tx core.Transaction) error { receivedB <- tx; return nil }
	addrA, stopA := start(a); defer stopA()
	addrB, stopB := start(b); defer stopB()
	a.SetAdvertiseAddr(addrA)
	b.SetAdvertiseAddr(addrB)

	if err := a.Sync(addrB); err != nil { t.Fatalf("A sync B: %v", err) }
	if !a.Peers[addrB] || !b.Peers[addrA] {
		t.Fatalf("peer registration not reciprocal: A=%v B=%v", a.Peers, b.Peers)
	}
	txAB := core.Transaction{ID: "a-to-b"}
	relayAB := a.BroadcastTransaction(txAB)
	if relayAB.Attempted != 1 || relayAB.Accepted != 1 || len(relayAB.Errors) != 0 {
		t.Fatalf("A did not receive a positive peer acceptance: %+v", relayAB)
	}
	select {
	case got := <-receivedB:
		if got.ID != txAB.ID { t.Fatalf("B received %q, want %q", got.ID, txAB.ID) }
	case <-time.After(2*time.Second):
		t.Fatal("B did not receive A transaction")
	}
	txBA := core.Transaction{ID: "b-to-a"}
	relayBA := b.BroadcastTransaction(txBA)
	if relayBA.Attempted != 1 || relayBA.Accepted != 1 || len(relayBA.Errors) != 0 {
		t.Fatalf("B did not receive a positive peer acceptance: %+v", relayBA)
	}
	select {
	case got := <-receivedA:
		if got.ID != txBA.ID { t.Fatalf("A received %q, want %q", got.ID, txBA.ID) }
	case <-time.After(2*time.Second):
		t.Fatal("A did not receive B transaction")
	}
}

func TestStatusSeparatesKnownPeersFromFreshAuthenticatedSyncs(t *testing.T) {
	n := New("127.0.0.1:0", core.NewGenesis(1), nil)
	n.AddPeer("127.0.0.1:18338")
	n.Mu.Lock()
	n.PeerLastSeen["127.0.0.1:18338"] = time.Now().Add(-2 * PeerFreshnessWindow)
	n.Peers["127.0.0.1:18339"] = true
	n.PeerLastSeen["127.0.0.1:18339"] = time.Now().UTC()
	n.Mu.Unlock()

	status := n.Status()
	if status.PeerCount != 2 {
		t.Fatalf("expected two known peers, got %+v", status)
	}
	if status.ActivePeerCount != 1 {
		t.Fatalf("expected only one fresh peer, got %+v", status)
	}
	if status.SynchronizedPeerCount != 0 {
		t.Fatalf("a peer without a verified matching tip must not count as synchronized: %+v", status)
	}
	if _, ok := status.PeerLastSeen["127.0.0.1:18338"]; !ok {
		t.Fatal("expected last-seen timestamp for stale known peer")
	}
}


func TestStatusRejectsFreshPeerWithMismatchedTipAndStaleMatchingTip(t *testing.T) {
	chain := core.NewGenesis(1)
	peer := "127.0.0.1:18340"
	n := New("127.0.0.1:0", chain, nil)
	n.Mu.Lock()
	n.Peers[peer] = true
	n.PeerLastSeen[peer] = time.Now().UTC()
	n.PeerTips[peer] = PeerTip{Height: 0, TipHash: "different-canonical-tip"}
	n.Mu.Unlock()

	if status := n.Status(); status.ActivePeerCount != 1 || status.SynchronizedPeerCount != 0 {
		t.Fatalf("fresh peer with a mismatched tip must not count as synchronized: %+v", status)
	}

	n.Mu.Lock()
	n.PeerTips[peer] = PeerTip{Height: 0, TipHash: chain.Blocks[0].Hash}
	n.PeerLastSeen[peer] = time.Now().Add(-2 * PeerFreshnessWindow)
	n.Mu.Unlock()

	if status := n.Status(); status.ActivePeerCount != 0 || status.SynchronizedPeerCount != 0 {
		t.Fatalf("stale peer with a matching historical tip must not count as synchronized: %+v", status)
	}
}


func TestCanonicalBranchCommitHookRunsBeforeAdoption(t *testing.T) {
	local := core.NewGenesis(1)
	if _, err := local.Mine("btc0000000000000000000000000000000000000000000000000000000000000000", nil); err != nil { t.Fatal(err) }
	remote := core.NewGenesis(1)
	if _, err := remote.Mine("btc0000000000000000000000000000000000000000000000000000000000000001", nil); err != nil { t.Fatal(err) }
	if _, err := remote.Mine("btc0000000000000000000000000000000000000000000000000000000000000001", nil); err != nil { t.Fatal(err) }
	n := New("127.0.0.1:0", local, nil)
	called := false
	n.OnCanonicalBranch = func(oldChain, candidate *core.Chain, orphaned, attached []core.Transaction) error {
		called = true
		if len(oldChain.Blocks) != 2 || len(candidate.Blocks) != 3 {
			t.Fatalf("hook saw unexpected chain lengths: old=%d candidate=%d", len(oldChain.Blocks), len(candidate.Blocks))
		}
		if len(local.Blocks) != 2 {
			t.Fatal("live canonical chain changed before paired commit hook")
		}
		return nil
	}
	if err := n.acceptChain(remote); err != nil { t.Fatalf("accept chain: %v", err) }
	if !called { t.Fatal("canonical branch commit hook was not called") }
	if len(local.Blocks) != 3 { t.Fatalf("expected adopted height 2, got %d blocks", len(local.Blocks)) }
}

func TestCanonicalBranchCommitHookCanVetoWithoutChangingCanonicalChain(t *testing.T) {
	local := core.NewGenesis(1)
	if _, err := local.Mine("btc0000000000000000000000000000000000000000000000000000000000000000", nil); err != nil { t.Fatal(err) }
	originalTip := local.Blocks[len(local.Blocks)-1].Hash
	remote := core.NewGenesis(1)
	if _, err := remote.Mine("btc0000000000000000000000000000000000000000000000000000000000000001", nil); err != nil { t.Fatal(err) }
	if _, err := remote.Mine("btc0000000000000000000000000000000000000000000000000000000000000001", nil); err != nil { t.Fatal(err) }
	n := New("127.0.0.1:0", local, nil)
	n.OnCanonicalBranch = func(oldChain, candidate *core.Chain, orphaned, attached []core.Transaction) error {
		return errors.New("paired BTC/EVM journal refused publication")
	}
	if err := n.acceptChain(remote); err == nil {
		t.Fatal("expected paired canonical commit rejection")
	}
	if len(local.Blocks) != 2 || local.Blocks[len(local.Blocks)-1].Hash != originalTip {
		t.Fatal("canonical BTC chain changed after paired commit rejection")
	}
}
