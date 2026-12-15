package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"bitcoin-core-v3/internal/core"
	"bitcoin-core-v3/internal/p2p"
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

func startNodeProcess(t *testing.T, binary, dataDir, rpcAddress, peerAddress string) (*exec.Cmd, *bytes.Buffer) {
	t.Helper()
	args := []string{"-data", dataDir, "-listen", "127.0.0.1:0", "-rpc", rpcAddress}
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

// TestProcessRestartReloadsPersistedReorgedChain starts a real node process,
// syncs it to a heavier peer branch, verifies that the accepted branch is
// persisted, kills the process, then starts a fresh process from the same data
// directory and checks that the canonical tip survives restart.
func TestProcessRestartReloadsPersistedReorgedChain(t *testing.T) {
	dataDir := t.TempDir()
	chainPath := filepath.Join(dataDir, "chain.json")

	local := core.NewGenesis(12)
	if _, err := local.MineAt("btclocalrestart", nil, 60); err != nil {
		t.Fatalf("mine local branch: %v", err)
	}
	if err := store.Save(chainPath, local); err != nil {
		t.Fatalf("persist initial local branch: %v", err)
	}

	remote := core.NewGenesis(12)
	if _, err := remote.MineAt("btcremoterestart", nil, 60); err != nil {
		t.Fatalf("mine remote block 1: %v", err)
	}
	if _, err := remote.MineAt("btcremoterestart", nil, 120); err != nil {
		t.Fatalf("mine remote block 2: %v", err)
	}
	wantHeight := len(remote.Blocks) - 1
	wantHash := remote.Blocks[len(remote.Blocks)-1].Hash

	peer := p2p.New(freeTCPAddress(t), remote, nil)
	if err := peer.Listen(); err != nil {
		t.Fatalf("start test peer: %v", err)
	}

	binary := buildNodeBinary(t)
	rpcAddress := freeTCPAddress(t)
	first, firstOutput := startNodeProcess(t, binary, dataDir, rpcAddress, peer.Addr)
	waitForTip(t, first, firstOutput, rpcAddress, wantHeight, wantHash)

	persisted, err := store.Load(chainPath, 12)
	if err != nil {
		t.Fatalf("load chain after peer reorg: %v", err)
	}
	if got := persisted.Blocks[len(persisted.Blocks)-1].Hash; got != wantHash {
		t.Fatalf("persisted tip after reorg = %s, want %s", got, wantHash)
	}
	stopNodeProcess(t, first)

	second, secondOutput := startNodeProcess(t, binary, dataDir, rpcAddress, "")
	waitForTip(t, second, secondOutput, rpcAddress, wantHeight, wantHash)
	stopNodeProcess(t, second)

	if _, err := os.Stat(chainPath); err != nil {
		t.Fatalf("chain database missing after restart: %v", err)
	}
}
