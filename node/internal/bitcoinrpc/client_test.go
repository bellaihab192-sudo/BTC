package bitcoinrpc

import (
  "context"
  "encoding/json"
  "net/http"
  "net/http/httptest"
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

func TestBlockchainInfoIsReadOnly(t *testing.T) {
  calls := 0
  srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    var req rpcRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
      t.Fatal(err)
    }
    calls++
    if req.Method != "getblockchaininfo" {
      t.Fatalf("unexpected RPC method %q", req.Method)
    }
    w.Header().Set("Content-Type", "application/json")
    _, _ = w.Write([]byte(`{"result":{"chain":"main","blocks":900000,"headers":900000,"initialblockdownload":false},"error":null,"id":"btc-mainnet-gateway"}`))
  }))
  defer srv.Close()
  c := &Client{endpoint: srv.URL, http: srv.Client()}
  info, err := c.BlockchainInfo(context.Background())
  if err != nil {
    t.Fatal(err)
  }
  if info.Chain != "main" || info.Blocks != 900000 || info.InitialBlockDownload || calls != 1 {
    t.Fatalf("unexpected read-only status result: %+v calls=%d", info, calls)
  }
}
