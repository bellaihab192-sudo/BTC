package nodehttpe2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"bitcoin-core-v3/internal/core"
	"bitcoin-core-v3/internal/store"
	"bitcoin-core-v3/internal/wallet"
)

type historyResponse struct {
	Transactions []struct {
		Status          string `json:"status"`
		ReceivedSatoshi int64  `json:"received_satoshi"`
	} `json:"transactions"`
}

func freeAddress(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil { t.Fatal(err) }
	return addr
}

func startNode(t *testing.T, binary, dataDir, p2pAddr, rpcAddr, peer string) *exec.Cmd {
	t.Helper()
	args := []string{"-data", dataDir, "-listen", p2pAddr, "-rpc", rpcAddr}
	if peer != "" { args = append(args, "-peer", peer) }
	cmd := exec.Command(binary, args...)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil { t.Fatalf("start node: %v", err) }
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	})
	client := &http.Client{Timeout: 500 * time.Millisecond}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get("http://" + rpcAddr + "/health")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK { return cmd }
		}
		if cmd.ProcessState != nil && cmd.ProcessState.Exited() {
			t.Fatalf("node exited before health check: %s", output.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("node did not become healthy at %s: %s", rpcAddr, output.String())
	return nil
}

func stopNode(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if cmd == nil || cmd.Process == nil { return }
	_ = cmd.Process.Kill()
	_, _ = cmd.Process.Wait()
	cmd.Process = nil
}

func findTransfer(history historyResponse, amount int64) (string, bool) {
	for _, tx := range history.Transactions {
		if tx.ReceivedSatoshi == amount { return tx.Status, true }
	}
	return "", false
}

func getHistory(t *testing.T, rpcAddr, address string) historyResponse {
	t.Helper()
	resp, err := http.Get("http://" + rpcAddr + "/api/v1/wallet/history?address=" + url.QueryEscape(address))
	if err != nil { t.Fatalf("GET wallet history: %v", err) }
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("wallet history HTTP %d: %s", resp.StatusCode, body)
	}
	var result historyResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil { t.Fatalf("decode wallet history: %v", err) }
	return result
}

// TestProductionHTTPTransactionLifecycle starts two independent production
// node processes and exercises POST /tx, peer ACK, receiver wallet history,
// mempool restart recovery, and block confirmation through HTTP.
func TestProductionHTTPTransactionLifecycle(t *testing.T) {
	if testing.Short() { t.Skip("production two-process HTTP E2E") }
	root, err := filepath.Abs("../..")
	if err != nil { t.Fatal(err) }
	binary := filepath.Join(t.TempDir(), "btc-node")
	build := exec.Command("go", "build", "-o", binary, "../../cmd/node")
	build.Dir = filepath.Join(root, "tools", "node-http-e2e")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build production node binary: %v\n%s", err, out)
	}

	sender, err := wallet.New()
	if err != nil { t.Fatal(err) }
	receiver, err := wallet.New()
	if err != nil { t.Fatal(err) }

	seed := core.NewGenesis(1)
	for i := 0; i < int(core.CoinbaseMaturity)+1; i++ {
		if _, err := seed.Mine(sender.Address, nil); err != nil {
			t.Fatalf("prepare mature sender UTXOs at block %d: %v", i+1, err)
		}
	}
	baseDir := t.TempDir()
	receiverDir := filepath.Join(baseDir, "receiver")
	senderDir := filepath.Join(baseDir, "sender")
	for _, dir := range []string{receiverDir, senderDir} {
		if err := os.MkdirAll(dir, 0700); err != nil { t.Fatal(err) }
		if err := store.Save(filepath.Join(dir, "chain.json"), seed); err != nil { t.Fatal(err) }
	}

	receiverP2P, senderP2P := freeAddress(t), freeAddress(t)
	receiverRPC, senderRPC := freeAddress(t), freeAddress(t)
	receiverProc := startNode(t, binary, receiverDir, receiverP2P, receiverRPC, "")
	_ = startNode(t, binary, senderDir, senderP2P, senderRPC, receiverP2P)

	spendable := make([]core.UTXO, 0)
	nextHeight := uint64(len(seed.Blocks))
	for _, u := range seed.FindUTXOs(sender.Address) {
		if !u.Coinbase || (nextHeight >= u.Height && nextHeight-u.Height >= core.CoinbaseMaturity) {
			spendable = append(spendable, u)
		}
	}
	tx, err := sender.CreateTransaction(spendable, receiver.Address, core.Unit, 0)
	if err != nil { t.Fatalf("create signed UTXO transaction: %v", err) }
	payload, err := json.Marshal(tx)
	if err != nil { t.Fatal(err) }
	post, err := http.Post("http://"+senderRPC+"/tx", "application/json", bytes.NewReader(payload))
	if err != nil { t.Fatalf("POST sender /tx: %v", err) }
	postBody, _ := io.ReadAll(post.Body)
	_ = post.Body.Close()
	if post.StatusCode != http.StatusOK {
		t.Fatalf("sender /tx returned HTTP %d: %s", post.StatusCode, postBody)
	}
	var accepted map[string]any
	if err := json.Unmarshal(postBody, &accepted); err != nil { t.Fatalf("decode /tx response: %v", err) }
	if accepted["status"] != "accepted_and_acknowledged_by_peers" {
		t.Fatalf("sender did not receive peer ACK: %s", postBody)
	}

	pendingDeadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(pendingDeadline) {
		h := getHistory(t, receiverRPC, receiver.Address)
		if status, ok := findTransfer(h, core.Unit); ok && status == "pending" { break }
		time.Sleep(50 * time.Millisecond)
	}
	pending := getHistory(t, receiverRPC, receiver.Address)
	if status, ok := findTransfer(pending, core.Unit); !ok || status != "pending" {
		t.Fatalf("receiver HTTP history did not show the transfer as pending: %+v", pending)
	}

	balanceResp, err := http.Get("http://" + receiverRPC + "/api/v1/wallet/balance?address=" + url.QueryEscape(receiver.Address))
	if err != nil { t.Fatal(err) }
	var balance struct { Spendable int64 `json:"spendable_balance_satoshi"` }
	if err := json.NewDecoder(balanceResp.Body).Decode(&balance); err != nil { t.Fatal(err) }
	_ = balanceResp.Body.Close()
	if balance.Spendable != 0 { t.Fatalf("pending funds became spendable before confirmation: %d", balance.Spendable) }

	stopNode(t, receiverProc)
	receiverProc = startNode(t, binary, receiverDir, receiverP2P, receiverRPC, "")
	recovered := getHistory(t, receiverRPC, receiver.Address)
	if status, ok := findTransfer(recovered, core.Unit); !ok || status != "pending" {
		t.Fatalf("receiver did not restore the pending transfer after process restart: %+v", recovered)
	}

	miningBody, _ := json.Marshal(map[string]string{"address": receiver.Address})
	mineResp, err := http.Post("http://"+receiverRPC+"/api/v1/mining/start", "application/json", bytes.NewReader(miningBody))
	if err != nil { t.Fatalf("start production mining endpoint: %v", err) }
	mineReply, _ := io.ReadAll(mineResp.Body)
	_ = mineResp.Body.Close()
	if mineResp.StatusCode != http.StatusOK { t.Fatalf("mining start returned HTTP %d: %s", mineResp.StatusCode, mineReply) }

	confirmDeadline := time.Now().Add(20 * time.Second)
	var confirmed historyResponse
	for time.Now().Before(confirmDeadline) {
		confirmed = getHistory(t, receiverRPC, receiver.Address)
		if status, ok := findTransfer(confirmed, core.Unit); ok && status == "confirmed" { break }
		time.Sleep(100 * time.Millisecond)
	}
	_, _ = http.Post("http://"+receiverRPC+"/api/v1/mining/stop", "application/json", bytes.NewReader(nil))
	if status, ok := findTransfer(confirmed, core.Unit); !ok || status != "confirmed" {
		t.Fatalf("wallet history did not transition the sent transfer to confirmed: %+v", confirmed)
	}
}
