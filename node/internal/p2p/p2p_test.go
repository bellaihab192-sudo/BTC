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
	select {
	case received := <-got:
		if received.ID != tx.ID {
			t.Fatalf("got %q, want %q", received.ID, tx.ID)
		}
	case <-serverDone:
		select {
		case received := <-got:
			if received.ID != tx.ID {
				t.Fatalf("got %q, want %q", received.ID, tx.ID)
			}
		default:
			t.Fatal("connection closed before transaction dispatch")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for transaction dispatch")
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
	if n.Peers[listener.Addr().String()] {
		t.Fatal("rejected peer was incorrectly registered")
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
	if !n.Peers[listener.Addr().String()] {
		t.Fatal("valid peer was not registered")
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


func makePeerEVMBranch(t *testing.T, difficulty int, blocks int) *core.Chain {
	t.Helper()
	remote := core.NewGenesis(difficulty)
	for i := 0; i < blocks-1; i++ {
		if _, err := remote.MineAt("btc-peer-branch", nil, remote.Blocks[len(remote.Blocks)-1].Timestamp+1); err != nil {
			t.Fatal(err)
		}
	}
	if blocks < 2 {
		t.Fatal("EVM branch fixture needs at least two blocks")
	}
	evmBlock, err := remote.MineAt("btc-peer-branch", nil, remote.Blocks[len(remote.Blocks)-1].Timestamp+1)
	if err != nil {
		t.Fatal(err)
	}
	evmBlock.EVM = &core.EVMBlockCommitment{
		Version: 1, StateRoot: "1111111111111111111111111111111111111111111111111111111111111111",
	}
	for {
		evmBlock.Hash = ""
		encoded, marshalErr := json.Marshal(evmBlock)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		evmBlock.Hash = core.DoubleHash(encoded)
		if core.HasWork(evmBlock.Hash, remote.ExpectedDifficulty(evmBlock.Height)) {
			break
		}
		evmBlock.Nonce++
	}
	// The peer's advertised branch is untrusted. Its local derived UTXO view is
	// intentionally not used by acceptChain; every block is replayed locally.
	remote.Blocks[len(remote.Blocks)-1] = evmBlock
	return remote
}

func TestP2PRejectsEVMBranchWithoutAtomicValidator(t *testing.T) {
	local := core.NewGenesis(1)
	remote := makePeerEVMBranch(t, 1, 2)
	before, err := json.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	n := New("127.0.0.1:0", local, nil)
	if err := n.acceptChain(remote); err == nil {
		t.Fatal("expected EVM-bearing peer branch to fail closed")
	}
	after, err := json.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("rejected EVM branch changed canonical BTC state")
	}
}

func TestP2PValidatesWinningEVMBranchExactlyOnceBeforeAdoption(t *testing.T) {
	local := core.NewGenesis(1)
	remote := makePeerEVMBranch(t, 1, 2)
	n := New("127.0.0.1:0", local, nil)
	calls := 0
	n.OnEVMBranch = func(candidate *core.Chain, branch []core.Block) error {
		calls++
		if len(branch) != 2 || len(candidate.Blocks) != 3 {
			t.Fatalf("validator did not receive complete branch: branch=%d candidate=%d", len(branch), len(candidate.Blocks))
		}
		if branch[0].EVM != nil || branch[1].EVM == nil {
			t.Fatal("expected EVM commitment on final candidate block")
		}
		return nil
	}
	if err := n.acceptChain(remote); err != nil {
		t.Fatalf("winning EVM branch rejected: %v", err)
	}
	if calls != 1 {
		t.Fatalf("EVM branch validator called %d times, want exactly once", calls)
	}
	if len(local.Blocks) != 3 || local.Blocks[2].EVM == nil {
		t.Fatal("validated peer EVM branch was not adopted")
	}
}

func TestP2PSkipsEVMCommitForLosingBranch(t *testing.T) {
	local := core.NewGenesis(1)
	for i := 0; i < 3; i++ {
		if _, err := local.MineAt("btc-local-longer", nil, local.Blocks[len(local.Blocks)-1].Timestamp+1); err != nil {
			t.Fatal(err)
		}
	}
	remote := makePeerEVMBranch(t, 1, 2)
	n := New("127.0.0.1:0", local, nil)
	calls := 0
	n.OnEVMBranch = func(candidate *core.Chain, branch []core.Block) error {
		calls++
		return nil
	}
	if err := n.acceptChain(remote); err != nil {
		t.Fatalf("losing peer branch should be ignored, got error: %v", err)
	}
	if calls != 0 {
		t.Fatalf("EVM durable validator called %d times for losing branch", calls)
	}
	if len(local.Blocks) != 4 {
		t.Fatal("losing peer branch changed local canonical chain")
	}
}


func TestP2PAtomicEVMCallbackFailureLeavesCanonicalChainUntouched(t *testing.T) {
	local := core.NewGenesis(1)
	remote := makePeerEVMBranch(t, 1, 2)
	before, err := json.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	n := New("127.0.0.1:0", local, nil)
	calls := 0
	n.OnEVMBranch = func(candidate *core.Chain, branch []core.Block) error {
		calls++
		return errors.New("paired BTC/EVM journal publication failed")
	}
	if err := n.acceptChain(remote); err == nil {
		t.Fatal("expected failed paired EVM publication to reject peer branch")
	}
	after, err := json.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || string(before) != string(after) {
		t.Fatal("failed paired publication changed canonical BTC chain or callback count")
	}
}


func TestP2PAcceptsNativeOnlyBranchWithoutEVMCoordinator(t *testing.T) {
	local := core.NewGenesis(1)
	remote := core.NewGenesis(1)
	for i := 0; i < 2; i++ {
		if _, err := remote.MineAt("btc-pre-evm-peer", nil, remote.Blocks[len(remote.Blocks)-1].Timestamp+1); err != nil {
			t.Fatal(err)
		}
	}
	n := New("127.0.0.1:0", local, nil)
	if err := n.acceptChain(remote); err != nil {
		t.Fatalf("native-only BTC branch should remain admissible without EVM activation: %v", err)
	}
	if len(local.Blocks) != 3 {
		t.Fatalf("native branch not adopted: height=%d", len(local.Blocks)-1)
	}
}

func TestP2PInvokesConfiguredPairedCoordinatorForNativeOnlyBranch(t *testing.T) {
	local := core.NewGenesis(1)
	remote := core.NewGenesis(1)
	for i := 0; i < 2; i++ {
		if _, err := remote.MineAt("btc-pre-evm-paired-peer", nil, remote.Blocks[len(remote.Blocks)-1].Timestamp+1); err != nil {
			t.Fatal(err)
		}
	}
	n := New("127.0.0.1:0", local, nil)
	calls := 0
	n.OnEVMBranch = func(candidate *core.Chain, branch []core.Block) error {
		calls++
		if len(branch) != 2 || len(candidate.Blocks) != 3 {
			t.Fatal("paired coordinator did not receive the complete native branch")
		}
		for _, block := range branch {
			if block.EVM != nil {
				t.Fatal("native-only fixture unexpectedly contains EVM commitment")
			}
		}
		return nil
	}
	if err := n.acceptChain(remote); err != nil {
		t.Fatalf("paired native branch rejected: %v", err)
	}
	if calls != 1 || len(local.Blocks) != 3 {
		t.Fatalf("paired native branch mismatch: callback calls=%d height=%d", calls, len(local.Blocks)-1)
	}
}


func TestP2PRejectsNativeOnlyWinningReorgAfterCanonicalEVMActivation(t *testing.T) {
	local := core.NewGenesis(1)
	// Model an already-activated canonical history. The EVM marker is
	// intentionally attached to the existing local history; the peer's
	// heavier branch below contains only native BTC blocks.
	local.Blocks[0].EVM = &core.EVMBlockCommitment{Version: 1}
	before, err := json.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}

	remote := core.NewGenesis(1)
	for i := 0; i < 2; i++ {
		if _, err := remote.MineAt("btc-native-only-peer", nil, remote.Blocks[len(remote.Blocks)-1].Timestamp+1); err != nil {
			t.Fatal(err)
		}
	}
	n := New("127.0.0.1:0", local, nil)
	if err := n.acceptChain(remote); err == nil {
		t.Fatal("native-only winning branch was accepted after canonical EVM activation without paired coordinator")
	}
	after, err := json.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("rejected native-only reorganization changed canonical BTC/EVM history")
	}
}
