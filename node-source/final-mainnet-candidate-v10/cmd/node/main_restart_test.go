package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"bitcoin-core-v3/internal/core"
	"bitcoin-core-v3/internal/store"
)

type reserveTip struct {
	Height  int    `json:"height"`
	TipHash string `json:"tip_hash"`
}

func freeTCPAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return address
}

func buildNodeBinary(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "btc-node-restart-test")
	cmd := exec.Command("go", "build", "-trimpath", "-o", binary, ".")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build node binary: %v\n%s", err, output)
	}
	return binary
}

func startNodeProcess(t *testing.T, binary, dataDir, listenAddress, rpcAddress, peerAddress string) (*exec.Cmd, *bytes.Buffer) {
	t.Helper()
	args := []string{"-data", dataDir, "-listen", listenAddress, "-rpc", rpcAddress}
	if peerAddress != "" {
		args = append(args, "-peer", peerAddress)
	}
	cmd := exec.Command(binary, args...)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start node process: %v", err)
	}
	return cmd, &output
}

func stopNodeProcess(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

func waitForTip(t *testing.T, cmd *exec.Cmd, output *bytes.Buffer, rpcAddress string, wantHeight int, wantHash string) {
	t.Helper()
	client := &http.Client{Timeout: 500 * time.Millisecond}
	deadline := time.Now().Add(12 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		if cmd.ProcessState != nil && cmd.ProcessState.Exited() {
			t.Fatalf("node process exited before becoming ready: %v\n%s", cmd.ProcessState, output.String())
		}
		resp, err := client.Get("http://" + rpcAddress + "/api/v1/liquidity/reserves")
		if err == nil {
			var tip reserveTip
			decodeErr := json.NewDecoder(resp.Body).Decode(&tip)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK && decodeErr == nil && tip.Height == wantHeight && tip.TipHash == wantHash {
				return
			}
			if decodeErr != nil {
				lastErr = decodeErr
			} else {
				lastErr = fmt.Errorf("tip height/hash = %d/%s, want %d/%s", tip.Height, tip.TipHash, wantHeight, wantHash)
			}
		} else {
			lastErr = err
		}
		time.Sleep(75 * time.Millisecond)
	}
	t.Fatalf("node did not reach expected canonical tip: %v\n%s", lastErr, output.String())
}

// TestTwoProcessSyncReorgAndRestart launches two independent node OS
// processes. The second process syncs from the first, adopts a heavier branch,
// persists it, and then reloads the same canonical tip after a process restart.
func TestTwoProcessSyncReorgAndRestart(t *testing.T) {
	dataA, dataB := t.TempDir(), t.TempDir()
	chainA := core.NewGenesis(12)
	if _, err := chainA.MineAt("btcremoteprocess", nil, 60); err != nil {
		t.Fatalf("mine peer block 1: %v", err)
	}
	if _, err := chainA.MineAt("btcremoteprocess", nil, 120); err != nil {
		t.Fatalf("mine peer block 2: %v", err)
	}
	if err := store.Save(filepath.Join(dataA, "chain.json"), chainA); err != nil {
		t.Fatalf("persist peer chain: %v", err)
	}

	chainB := core.NewGenesis(12)
	if _, err := chainB.MineAt("btclocalprocess", nil, 60); err != nil {
		t.Fatalf("mine local block: %v", err)
	}
	if err := store.Save(filepath.Join(dataB, "chain.json"), chainB); err != nil {
		t.Fatalf("persist local chain: %v", err)
	}

	wantHeight := len(chainA.Blocks) - 1
	wantHash := chainA.Blocks[len(chainA.Blocks)-1].Hash
	binary := buildNodeBinary(t)
	listenA, rpcA := freeTCPAddress(t), freeTCPAddress(t)
	listenB, rpcB := freeTCPAddress(t), freeTCPAddress(t)

	nodeA, outputA := startNodeProcess(t, binary, dataA, listenA, rpcA, "")
	waitForTip(t, nodeA, outputA, rpcA, wantHeight, wantHash)

	nodeB, outputB := startNodeProcess(t, binary, dataB, listenB, rpcB, listenA)
	waitForTip(t, nodeB, outputB, rpcB, wantHeight, wantHash)

	persisted, err := store.Load(filepath.Join(dataB, "chain.json"), 12)
	if err != nil {
		t.Fatalf("load chain after process-to-process reorg: %v", err)
	}
	if got := persisted.Blocks[len(persisted.Blocks)-1].Hash; got != wantHash {
		t.Fatalf("persisted tip after process-to-process reorg = %s, want %s", got, wantHash)
	}
	stopNodeProcess(t, nodeB)

	restartedB, restartedOutput := startNodeProcess(t, binary, dataB, listenB, rpcB, "")
	waitForTip(t, restartedB, restartedOutput, rpcB, wantHeight, wantHash)
	stopNodeProcess(t, restartedB)
	stopNodeProcess(t, nodeA)
}
