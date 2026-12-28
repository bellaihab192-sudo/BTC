package bitcoinrpc

import (
	"context"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewCoreClientRequiresCredentialsAndPrivateHTTP(t *testing.T) {
	if _, err := NewCoreClient("http://example.com:8332", "user", "pass", "reserve"); err == nil {
		t.Fatal("plain HTTP to a public host must be rejected")
	}
	if _, err := NewCoreClient("https://example.com:8332", "", "pass", "reserve"); err == nil {
		t.Fatal("missing RPC username must be rejected")
	}
	if _, err := NewCoreClient("https://user:pass@example.com:8332", "user", "pass", "reserve"); err == nil {
		t.Fatal("credentials embedded in the URL must be rejected")
	}
}

func TestBitcoinAmountConversionsAreExact(t *testing.T) {
	n, err := btcNumberFromSats(123456789)
	if err != nil || n.String() != "1.23456789" {
		t.Fatalf("unexpected BTC encoding: %s, %v", n, err)
	}
	sats, err := btcNumberToSats(json.Number("1.23456789"))
	if err != nil || sats != 123456789 {
		t.Fatalf("unexpected satoshi decoding: %d, %v", sats, err)
	}
	if _, err := btcNumberToSats(json.Number("0.000000001")); err == nil {
		t.Fatal("sub-satoshi precision must be rejected")
	}
}

func TestCoreClientRequiresDurablePersistenceBeforeBroadcast(t *testing.T) {
	calls := make([]string, 0, 8)
	persisted := false
	var psbtParams []json.RawMessage
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, pass, ok := r.BasicAuth(); !ok || user != "rpc-user" || pass != "rpc-pass" {
			t.Errorf("RPC basic authentication missing or incorrect")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode RPC request: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		calls = append(calls, req.Method)
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "getblockchaininfo":
			_, _ = w.Write([]byte(`{"result":{"chain":"main","blocks":900000,"headers":900000,"initialblockdownload":false},"error":null}`))
		case "getwalletinfo":
			_, _ = w.Write([]byte(`{"result":{"walletname":"reserve","private_keys_enabled":true},"error":null}`))
		case "walletcreatefundedpsbt":
			_ = json.NewDecoder(bytes.NewReader(mustJSON(req.Params))).Decode(&psbtParams)
			_, _ = w.Write([]byte(`{"result":{"psbt":"unsigned-psbt","fee":0.00001000},"error":null}`))
		case "walletprocesspsbt":
			_, _ = w.Write([]byte(`{"result":{"psbt":"signed-psbt","complete":true},"error":null}`))
		case "finalizepsbt":
			_, _ = w.Write([]byte(`{"result":{"hex":"00","complete":true},"error":null}`))
		case "decoderawtransaction":
			_, _ = w.Write([]byte(`{"result":{"txid":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"error":null}`))
		case "sendrawtransaction":
			if !persisted { t.Errorf("broadcast happened before durable persistence callback") }
			_, _ = w.Write([]byte(`{"result":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","error":null}`))
		default:
			t.Errorf("unexpected RPC method %q", req.Method)
			http.Error(w, "unexpected method", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	client, err := NewCoreClient(server.URL, "rpc-user", "rpc-pass", "reserve")
	if err != nil { t.Fatal(err) }
	result, err := client.PrepareSigned(context.Background(), []CoreOutpoint{{TxID:strings.Repeat("b",64),Vout:3}}, "bc1qexample", "bc1qchange", 100000, 2000, 1)
	if err != nil { t.Fatal(err) }
	if !result.PSBTCreated || !result.Signed || !result.Finalized || result.Broadcast {
		t.Fatalf("withdrawal pipeline did not complete: %+v", result)
	}
	if result.FeeSats != 1000 || result.TxID != strings.Repeat("a", 64) || result.SignedRawTxHex != "00" {
		t.Fatalf("unexpected execution result: %+v", result)
	}
	want := []string{"getblockchaininfo", "getwalletinfo", "walletcreatefundedpsbt", "walletprocesspsbt", "finalizepsbt", "decoderawtransaction"}
	if len(psbtParams) < 4 || !strings.Contains(string(psbtParams[0]), strings.Repeat("b",64)) || !strings.Contains(string(psbtParams[3]), `"add_inputs":false`) || !strings.Contains(string(psbtParams[3]), `"changeAddress":"bc1qchange"`) {
		t.Fatalf("PSBT was not restricted to reserved inputs and approved change address: %s", mustJSON(psbtParams))
	}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Fatalf("unexpected prepare RPC call sequence: %v", calls)
	}
	if _, err := client.BroadcastPersisted(context.Background(), result.SignedRawTxHex, result.TxID,
		func(_ context.Context, raw, txid string) error {
			if raw != result.SignedRawTxHex || txid != result.TxID { t.Fatal("persistence callback received different transaction") }
			persisted = true
			return nil
		}); err != nil { t.Fatal(err) }
	if !persisted { t.Fatal("durable persistence callback was not called") }
	if calls[len(calls)-1] != "sendrawtransaction" { t.Fatalf("broadcast was not last: %v", calls) }
}

func TestCoreClientRefusesNonMainnetBeforeWalletSpend(t *testing.T) {
	called := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		_, _ = w.Write([]byte(`{"result":{"chain":"test","blocks":1,"headers":1,"initialblockdownload":false},"error":null}`))
	}))
	defer server.Close()
	client, err := NewCoreClient(server.URL, "rpc-user", "rpc-pass", "reserve")
	if err != nil { t.Fatal(err) }
	if _, err := client.PrepareSigned(context.Background(), []CoreOutpoint{{TxID:strings.Repeat("b",64),Vout:3}}, "bc1qexample", "bc1qchange", 100000, 2000, 1); err == nil {
		t.Fatal("non-mainnet broadcast was accepted")
	}
	if called != 1 {
		t.Fatalf("wallet RPC must not be called after non-mainnet detection; calls=%d", called)
	}
}

func TestCoreTransactionStatusTracksConfirmations(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil { t.Fatal(err) }
		if req.Method != "gettransaction" { t.Fatalf("unexpected method %q", req.Method) }
		_, _ = w.Write([]byte(`{"result":{"txid":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","confirmations":3,"blockhash":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","blockheight":900001,"trusted":true},"error":null}`))
	}))
	defer server.Close()
	client, err := NewCoreClient(server.URL, "rpc-user", "rpc-pass", "reserve")
	if err != nil { t.Fatal(err) }
	status, err := client.TransactionStatus(context.Background(), strings.Repeat("a", 64))
	if err != nil { t.Fatal(err) }
	if status.Confirmations != 3 || status.BlockHeight != 900001 || !status.Trusted {
		t.Fatalf("unexpected transaction status: %+v", status)
	}
	if _, err := client.TransactionStatus(context.Background(), "not-a-txid"); err == nil {
		t.Fatal("malformed txid must be rejected")
	}
}

func TestReleasePSBTInputsUnlocksOnlyDecodedOutpoints(t *testing.T) {
	var methods []string
	var unlockParams any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil { t.Fatal(err) }
		methods = append(methods, req.Method)
		switch req.Method {
		case "decodepsbt":
			_, _ = w.Write([]byte(`{"result":{"tx":{"vin":[{"txid":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","vout":7}]}},"error":null}`))
		case "lockunspent":
			unlockParams = req.Params
			_, _ = w.Write([]byte(`{"result":true,"error":null}`))
		default:
			t.Fatalf("unexpected RPC method %q", req.Method)
		}
	}))
	defer server.Close()
	client, err := NewCoreClient(server.URL, "rpc-user", "rpc-pass", "reserve")
	if err != nil { t.Fatal(err) }
	if err := client.ReleasePSBTInputs(context.Background(), "cHNidP8="); err != nil { t.Fatal(err) }
	if len(methods) != 2 || methods[0] != "decodepsbt" || methods[1] != "lockunspent" { t.Fatalf("unexpected RPC sequence: %v", methods) }
	paramsBytes, _ := json.Marshal(unlockParams)
	var params []json.RawMessage
	if err := json.Unmarshal(paramsBytes, &params); err != nil { t.Fatal(err) }
	if len(params) != 2 { t.Fatalf("expected explicit outpoint list, got %s", paramsBytes) }
	raw := string(params[1])
	if !strings.Contains(raw, `"vout":7`) || strings.Contains(raw, `"unlock":true`) {
		t.Fatalf("unlock did not target exact input: %s", raw)
	}
}

func TestReleasePSBTInputsRefusesEmptyInputList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":{"tx":{"vin":[]}},"error":null}`))
	}))
	defer server.Close()
	client, err := NewCoreClient(server.URL, "rpc-user", "rpc-pass", "reserve")
	if err != nil { t.Fatal(err) }
	if err := client.ReleasePSBTInputs(context.Background(), "cHNidP8="); err == nil {
		t.Fatal("empty PSBT input list must not trigger unlock-all")
	}
}

func TestBroadcastPersistedRefusesWhenDatabaseVerificationFails(t *testing.T) {
	calls := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil { t.Fatal(err) }
		calls = append(calls, req.Method)
		if req.Method == "decoderawtransaction" {
			_, _ = w.Write([]byte(`{"result":{"txid":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"error":null}`))
			return
		}
		t.Fatalf("unexpected RPC method %q", req.Method)
	}))
	defer server.Close()
	client, err := NewCoreClient(server.URL, "rpc-user", "rpc-pass", "reserve")
	if err != nil { t.Fatal(err) }
	_, err = client.BroadcastPersisted(context.Background(), "00", strings.Repeat("a",64),
		func(context.Context,string,string) error { return context.DeadlineExceeded })
	if err == nil { t.Fatal("broadcast must fail when durable database verification fails") }
	if strings.Join(calls,",") != "decoderawtransaction" { t.Fatalf("broadcast RPC was called despite failed persistence: %v", calls) }
}


func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
