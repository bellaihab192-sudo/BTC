package bitcoinrpc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewRequiresHTTPS(t *testing.T) {
	if _, err := New("http://node.example/rpc"); err == nil {
		t.Fatal("expected HTTPS enforcement")
	}
	if _, err := New("https://user:pass@node.example/rpc"); err == nil {
		t.Fatal("embedded credentials must be rejected")
	}
}

func TestBroadcastRequiresBitcoinMainnet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":{"chain":"test","blocks":10,"headers":10},"error":null,"id":"btc-mainnet-gateway"}`))
	}))
	defer srv.Close()
	c := &Client{endpoint: srv.URL, http: srv.Client()}
	if _, _, err := c.BroadcastMainnet(context.Background(), "01000000"); err == nil || !strings.Contains(err.Error(), "not Bitcoin Mainnet") {
		t.Fatalf("expected mainnet gate, got %v", err)
	}
}

func TestBroadcastRefusesInitialBlockDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":{"chain":"main","blocks":10,"headers":100,"initialblockdownload":true},"error":null,"id":"btc-mainnet-gateway"}`))
	}))
	defer srv.Close()
	c := &Client{endpoint: srv.URL, http: srv.Client()}
	if _, _, err := c.BroadcastMainnet(context.Background(), "01000000"); err == nil || !strings.Contains(err.Error(), "initial block download") {
		t.Fatalf("expected initial block download gate, got %v", err)
	}
}

func TestBroadcastSignedRawTransaction(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-token") != "test-quicknode-token" {
			t.Errorf("QuickNode x-token header missing")
		}
		var req rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		calls++
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "getblockchaininfo" {
			_, _ = w.Write([]byte(`{"result":{"chain":"main","blocks":900000,"headers":900000,"initialblockdownload":false},"error":null,"id":"btc-mainnet-gateway"}`))
			return
		}
		if req.Method != "sendrawtransaction" {
			t.Fatalf("unexpected method %s", req.Method)
		}
		_, _ = w.Write([]byte(`{"result":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","error":null,"id":"btc-mainnet-gateway"}`))
	}))
	defer srv.Close()
	c := &Client{endpoint: srv.URL, token: "test-quicknode-token", http: srv.Client()}
	id, info, err := c.BroadcastMainnet(context.Background(), "01000000")
	if err != nil {
		t.Fatal(err)
	}
	if info.Chain != "main" || len(id) != 64 || calls != 2 {
		t.Fatalf("unexpected result: %s %+v calls=%d", id, info, calls)
	}
}

func TestRejectsMalformedRawTransactionBeforeRPC(t *testing.T) {
	c := &Client{endpoint: "https://node.example", http: http.DefaultClient}
	for _, raw := range []string{"", "0", "zz"} {
		if _, _, err := c.BroadcastMainnet(context.Background(), raw); err == nil {
			t.Fatalf("expected rejection for %q", raw)
		}
	}
}
