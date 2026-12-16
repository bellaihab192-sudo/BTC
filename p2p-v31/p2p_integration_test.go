package p2p

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bitcoin-core-v3/internal/core"
	"bitcoin-core-v3/internal/store"
)

// TestTwoIndependentNodesSynchronizeAndPropagateBlock exercises the V31
// handshake, initial chain sync, and subsequent block announcement over TCP.
func TestTwoIndependentNodesSynchronizeAndPropagateBlock(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	receivedTx := make(chan core.Transaction, 1)
	nodeA := New("node-a", core.NewGenesis(1), nil)
	nodeA.OnTransaction = func(tx core.Transaction) error { receivedTx <- tx; return nil }
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go nodeA.handle(conn)
		}
	}()

	nodeB := New("node-b", core.NewGenesis(1), nil)
	if err := nodeB.Sync(ln.Addr().String()); err != nil {
		t.Fatalf("node B initial sync failed: %v", err)
	}

	nodeB.Mu.Lock()
	_, err = nodeB.Chain.Mine("btc6a296345425b9f4f2d37b7124809986c01547ed7e40feb5c22e67a66d97f337d", nil)
	wantHeight := len(nodeB.Chain.Blocks) - 1
	wantHash := nodeB.Chain.Blocks[len(nodeB.Chain.Blocks)-1].Hash
	nodeB.Mu.Unlock()
	if err != nil {
		t.Fatalf("node B failed to mine integration block: %v", err)
	}

	nodeB.Broadcast()

	deadline := time.Now().Add(5 * time.Second)
	adopted := false
	for time.Now().Before(deadline) {
		nodeA.Mu.Lock()
		gotHeight := len(nodeA.Chain.Blocks) - 1
		gotHash := nodeA.Chain.Blocks[len(nodeA.Chain.Blocks)-1].Hash
		nodeA.Mu.Unlock()
		if gotHeight == wantHeight && gotHash == wantHash {
			adopted = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !adopted {
		nodeA.Mu.Lock()
		gotHeight := len(nodeA.Chain.Blocks) - 1
		gotHash := nodeA.Chain.Blocks[len(nodeA.Chain.Blocks)-1].Hash
		nodeA.Mu.Unlock()
		t.Fatalf("node A did not adopt node B block: got height=%d hash=%s; want height=%d hash=%s",
			gotHeight, gotHash, wantHeight, wantHash)
	}

	tx := core.Transaction{ID: "v31-two-node-integration-tx"}
	nodeB.BroadcastTransaction(tx)
	select {
	case got := <-receivedTx:
		if got.ID != tx.ID {
			t.Fatalf("node A received transaction %q, want %q", got.ID, tx.ID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("node A did not receive transaction broadcast from node B")
	}
}


// TestTwoSeparateProcessesSynchronizeAndRelay verifies that two OS processes,
// not merely two Node values in one process, exchange a canonical block and a
// validated transaction over TCP. Durable restart is covered separately.
func TestTwoSeparateProcessesSynchronizeAndRelay(t *testing.T) {
	if os.Getenv("BTC_V31_SUBPROCESS_HELPER") == "1" {
		runV31SubprocessHelper(t)
		return
	}

	dir := t.TempDir()
	stateFile := filepath.Join(dir, "adopted-state")
	txFile := filepath.Join(dir, "received-tx")
	chainFile := filepath.Join(dir, "durable-chain.json")
	cmd := exec.Command(os.Args[0], "-test.run=^TestTwoSeparateProcessesSynchronizeAndRelay$")
	cmd.Env = append(os.Environ(),
		"BTC_V31_SUBPROCESS_HELPER=1",
		"BTC_V31_STATE_FILE="+stateFile,
		"BTC_V31_TX_FILE="+txFile,
		"BTC_V31_CHAIN_FILE="+chainFile,
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil { t.Fatal(err) }
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil { t.Fatal(err) }
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() {
		t.Fatalf("subprocess did not publish its listener address: %v", scanner.Err())
	}
	addr := strings.TrimSpace(scanner.Text())
	if _, _, err := net.SplitHostPort(addr); err != nil {
		t.Fatalf("subprocess returned invalid listener address %q: %v", addr, err)
	}

	node := New("parent", core.NewGenesis(1), nil)
	if err := node.Sync(addr); err != nil {
		t.Fatalf("parent failed initial sync with subprocess: %v", err)
	}
	node.AddPeer(addr)
	node.Mu.Lock()
	_, err = node.Chain.Mine("btc6a296345425b9f4f2d37b7124809986c01547ed7e40feb5c22e67a66d97f337d", nil)
	wantHeight := len(node.Chain.Blocks)-1
	wantHash := node.Chain.Blocks[len(node.Chain.Blocks)-1].Hash
	node.Mu.Unlock()
	if err != nil { t.Fatalf("parent mining failed: %v", err) }
	node.Broadcast()

	deadline := time.Now().Add(8*time.Second)
	for time.Now().Before(deadline) {
		if data, readErr := os.ReadFile(stateFile); readErr == nil {
			want := fmt.Sprintf("%d %s", wantHeight, wantHash)
			if strings.TrimSpace(string(data)) == want { break }
		}
		time.Sleep(25*time.Millisecond)
	}
	data, err := os.ReadFile(stateFile)
	if err != nil { t.Fatalf("subprocess did not persist adoption marker: %v", err) }
	if got, want := strings.TrimSpace(string(data)), fmt.Sprintf("%d %s", wantHeight, wantHash); got != want {
		t.Fatalf("subprocess adopted %q, want %q", got, want)
	}

	// Reload the child process canonical chain as a fresh node startup would.
	restarted, err := store.Load(chainFile, 1)
	if err != nil { t.Fatalf("durable chain restart/replay failed: %v", err) }
	if gotHeight, gotHash := len(restarted.Blocks)-1, restarted.Blocks[len(restarted.Blocks)-1].Hash; gotHeight != wantHeight || gotHash != wantHash {
		t.Fatalf("restarted chain tip mismatch: got height=%d hash=%s; want height=%d hash=%s", gotHeight, gotHash, wantHeight, wantHash)
	}

	tx := core.Transaction{ID:"v31-subprocess-relay-tx"}
	node.BroadcastTransaction(tx)
	deadline = time.Now().Add(5*time.Second)
	for time.Now().Before(deadline) {
		if data, readErr := os.ReadFile(txFile); readErr == nil && strings.TrimSpace(string(data)) == tx.ID { return }
		time.Sleep(25*time.Millisecond)
	}
	t.Fatal("separate process did not receive and acknowledge transaction relay")
}

func runV31SubprocessHelper(t *testing.T) {
	dir := filepath.Dir(os.Getenv("BTC_V31_STATE_FILE"))
	if dir == "." || os.Getenv("BTC_V31_TX_FILE") == "" || os.Getenv("BTC_V31_CHAIN_FILE") == "" {
		t.Fatal("subprocess test paths are missing")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	defer ln.Close()

	node := New("subprocess", core.NewGenesis(1), nil)
	node.OnUpdate = func() {
		node.Mu.Lock()
		state := fmt.Sprintf("%d %s", len(node.Chain.Blocks)-1, node.Chain.Blocks[len(node.Chain.Blocks)-1].Hash)
		saveErr := store.Save(os.Getenv("BTC_V31_CHAIN_FILE"), node.Chain)
		node.Mu.Unlock()
		if saveErr != nil { _ = os.WriteFile(os.Getenv("BTC_V31_STATE_FILE"), []byte("SAVE_ERROR: "+saveErr.Error()), 0600); return }
		_ = os.WriteFile(os.Getenv("BTC_V31_STATE_FILE"), []byte(state), 0600)
	}
	node.OnTransaction = func(tx core.Transaction) error {
		return os.WriteFile(os.Getenv("BTC_V31_TX_FILE"), []byte(tx.ID), 0600)
	}
	fmt.Println(ln.Addr().String())
	for {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil { return }
		go node.handle(conn)
	}
}
