package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func testQuickNodeRPC(t *testing.T, chain, genesis string, sends *atomic.Int32) rpcClient {
	t.Helper()
	const txid = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode RPC request: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "getblockchaininfo":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{
				"chain": chain, "blocks": 900000, "headers": 900000,
				"initialblockdownload": false, "bestblockhash": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			}, "error": nil, "id": req.ID})
		case "getblockhash":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": genesis, "error": nil, "id": req.ID})
		case "sendrawtransaction":
			sends.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"result": txid, "error": nil, "id": req.ID})
		default:
			t.Errorf("unexpected RPC method %q", req.Method)
			_ = json.NewEncoder(w).Encode(map[string]any{"result": nil, "error": map[string]any{"code": -32601, "message": "method not found"}, "id": req.ID})
		}
	}))
	t.Cleanup(server.Close)
	return rpcClient{url: server.URL, token: "unit-test-token", client: server.Client()}
}

func TestVerifyMainnetRequiresChainAndGenesis(t *testing.T) {
	tests := []struct {
		name, chain, genesis string
		wantErr bool
	}{
		{"Bitcoin Mainnet", "main", bitcoinMainnetGenesis, false},
		{"testnet", "test", bitcoinMainnetGenesis, true},
		{"signet", "signet", bitcoinMainnetGenesis, true},
		{"regtest", "regtest", bitcoinMainnetGenesis, true},
		{"wrong genesis", "main", "0000000000000000000000000000000000000000000000000000000000000000", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sends atomic.Int32
			client := testQuickNodeRPC(t, tt.chain, tt.genesis, &sends)
			_, _, err := client.verifyMainnet(context.Background())
			if (err != nil) != tt.wantErr {
				t.Fatalf("verifyMainnet() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestBroadcastMainnetNeverSendsOnWrongNetwork(t *testing.T) {
	var sends atomic.Int32
	client := testQuickNodeRPC(t, "test", bitcoinMainnetGenesis, &sends)
	if _, err := client.broadcastMainnet(context.Background(), "01000000000000000000"); err == nil {
		t.Fatal("expected non-Mainnet broadcast to be rejected")
	}
	if got := sends.Load(); got != 0 {
		t.Fatalf("sendrawtransaction called %d times on non-Mainnet", got)
	}
}

func TestBroadcastMainnetVerifiesIdentityBeforeSend(t *testing.T) {
	var sends atomic.Int32
	client := testQuickNodeRPC(t, "main", bitcoinMainnetGenesis, &sends)
	got, err := client.broadcastMainnet(context.Background(), "01000000000000000000")
	if err != nil {
		t.Fatalf("broadcastMainnet() error = %v", err)
	}
	const want = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if got != want {
		t.Fatalf("txid = %q, want %q", got, want)
	}
	if sends.Load() != 1 {
		t.Fatalf("sendrawtransaction calls = %d, want 1", sends.Load())
	}
}

func TestBroadcastMainnetRejectsMalformedRawTransaction(t *testing.T) {
	var sends atomic.Int32
	client := testQuickNodeRPC(t, "main", bitcoinMainnetGenesis, &sends)
	for _, raw := range []string{"", "0", "zz", "0x0102"} {
		if _, err := client.broadcastMainnet(context.Background(), raw); err == nil {
			t.Errorf("expected malformed transaction %q to be rejected", raw)
		}
	}
	if sends.Load() != 0 {
		t.Fatalf("sendrawtransaction called %d times for malformed data", sends.Load())
	}
}
