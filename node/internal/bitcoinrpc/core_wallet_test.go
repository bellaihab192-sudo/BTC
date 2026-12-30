package bitcoinrpc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const coreTestDestination = "1BoatSLRHtKNngkdXEeobR76b53LETtpyT"
const coreTestChange = "1BitcoinEaterAddressDontSendf59kuE"
const coreTestInput = "1111111111111111111111111111111111111111111111111111111111111111"

func coreRPCFixture(t *testing.T, chain string, unlocked int64) (*CoreWallet, *[]string) {
	t.Helper()
	methods := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "rpcuser" || pass != "rpcpass" {
			http.Error(w, "bad auth", http.StatusUnauthorized)
			return
		}
		var req struct { Method string `json:"method"`; Params []json.RawMessage `json:"params"` }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil { t.Errorf("decode RPC request: %v", err); return }
		methods = append(methods, req.Method)
		var result any
		switch req.Method {
		case "getblockchaininfo":
			result = map[string]any{"chain":chain,"initialblockdownload":false}
		case "getwalletinfo":
			result = map[string]any{"walletname":"reserve-main","unlocked_until":unlocked}
		case "walletcreatefundedpsbt":
			var options map[string]any
			if err:=json.Unmarshal(req.Params[3],&options); err!=nil { t.Errorf("decode options: %v",err) }
			if options["add_inputs"] != false { t.Errorf("PSBT must not add unreserved inputs: %#v",options) }
			if options["fee_rate"] != float64(1) { t.Errorf("fee_rate must be passed as 1 sat/vB, got %#v",options["fee_rate"]) }
			result = map[string]any{"psbt":"funded-psbt","fee":0.00001}
		case "walletprocesspsbt":
			result = map[string]any{"psbt":"signed-psbt"}
		case "finalizepsbt":
			result = map[string]any{"complete":true,"hex":"0200000001"}
		case "decoderawtransaction":
			result = map[string]any{
				"txid":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				"vin":[]any{map[string]any{"txid":coreTestInput,"vout":0}},
				"vout":[]any{
					map[string]any{"value":0.001,"scriptPubKey":map[string]any{"address":coreTestDestination}},
					map[string]any{"value":0.00899,"scriptPubKey":map[string]any{"address":coreTestChange}},
				},
			}
		default:
			t.Errorf("unexpected Core RPC method %s",req.Method)
			result = map[string]any{}
		}
		w.Header().Set("Content-Type","application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"result":result,"error":nil,"id":1})
	}))
	t.Cleanup(server.Close)
	client,err:=NewCoreWallet(CoreWalletConfig{URL:server.URL,Username:"rpcuser",Password:"rpcpass",Wallet:"reserve-main"})
	if err!=nil { t.Fatal(err) }
	return client,&methods
}

func validCoreSignRequest() MainnetSignRequest {
	return MainnetSignRequest{
		Network:"bitcoin-mainnet",Destination:coreTestDestination,AmountSats:100000,
		MaxFeeSats:2000,FeeRateSatVByte:1,ChangeAddress:coreTestChange,
		ReservedInputs:[]ReservedInput{{TxID:coreTestInput,Vout:0}},
	}
}

func TestCoreWalletSignsReservedMainnetPSBTWithoutBroadcast(t *testing.T) {
	client,methods:=coreRPCFixture(t,"main",1)
	result,err:=client.SignMainnetPSBT(context.Background(),validCoreSignRequest())
	if err!=nil { t.Fatal(err) }
	if result.Network!="bitcoin-mainnet" || !result.Signed || result.Broadcast || result.TxID=="" || result.RawTxHex!="0200000001" || result.FeeSats!="1000" {
		t.Fatalf("unexpected signed result: %#v",result)
	}
	want:=[]string{"getblockchaininfo","getwalletinfo","walletcreatefundedpsbt","walletprocesspsbt","finalizepsbt","decoderawtransaction"}
	if strings.Join(*methods,",")!=strings.Join(want,",") { t.Fatalf("RPC sequence = %v, want %v",*methods,want) }
}

func TestCoreWalletRefusesNonMainnetAndLockedWallet(t *testing.T) {
	client,methods:=coreRPCFixture(t,"test",1)
	if _,err:=client.SignMainnetPSBT(context.Background(),validCoreSignRequest()); err==nil || !strings.Contains(err.Error(),"Bitcoin Mainnet") { t.Fatalf("expected Mainnet refusal, got %v",err) }
	if len(*methods)!=1 { t.Fatalf("wallet calls must not proceed on Testnet: %v",*methods) }
	client,methods=coreRPCFixture(t,"main",0)
	if _,err:=client.SignMainnetPSBT(context.Background(),validCoreSignRequest()); err==nil || !strings.Contains(err.Error(),"locked") { t.Fatalf("expected locked wallet refusal, got %v",err) }
	if len(*methods)!=2 { t.Fatalf("PSBT must not be created for locked wallet: %v",*methods) }
}

func TestCoreWalletRejectsDuplicateInputsBeforeRPC(t *testing.T) {
	client,methods:=coreRPCFixture(t,"main",1)
	req:=validCoreSignRequest()
	req.ReservedInputs=append(req.ReservedInputs,req.ReservedInputs[0])
	if _,err:=client.SignMainnetPSBT(context.Background(),req); err==nil || !strings.Contains(err.Error(),"duplicate") { t.Fatalf("expected duplicate input refusal, got %v",err) }
	if len(*methods)!=0 { t.Fatalf("no RPC calls expected for invalid request: %v",*methods) }
}

func TestNewCoreWalletRejectsPublicPlainHTTP(t *testing.T) {
	_,err:=NewCoreWallet(CoreWalletConfig{URL:"http://example.com",Username:"u",Password:"p",Wallet:"w"})
	if err==nil { t.Fatal("expected credential transport rejection") }
}


func rawBroadcastFixture(t *testing.T, allowed bool, chain string) (*CoreWallet, *[]string) {
	t.Helper()
	methods := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode RPC request: %v", err)
			return
		}
		methods = append(methods, req.Method)
		var result any
		switch req.Method {
		case "getblockchaininfo":
			result = map[string]any{"chain": chain, "initialblockdownload": false}
		case "decoderawtransaction":
			result = map[string]any{"txid": strings.Repeat("a", 64)}
		case "testmempoolaccept":
			result = []any{map[string]any{"txid": strings.Repeat("a", 64), "allowed": allowed, "reject-reason": "missing-inputs"}}
		case "sendrawtransaction":
			result = strings.Repeat("a", 64)
		default:
			t.Errorf("unexpected RPC method %s", req.Method)
			result = map[string]any{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"result": result, "error": nil, "id": 1})
	}))
	t.Cleanup(server.Close)
	client, err := NewCoreWallet(CoreWalletConfig{URL: server.URL, Username: "rpcuser", Password: "rpcpass", Wallet: "reserve-main"})
	if err != nil {
		t.Fatal(err)
	}
	return client, &methods
}

func TestBroadcastMainnetRawTransactionSubmitsOnlyAfterMempoolAcceptance(t *testing.T) {
	client, methods := rawBroadcastFixture(t, true, "main")
	txid, err := client.BroadcastMainnetRawTransaction(context.Background(), "0200000001", strings.Repeat("a", 64), 0.1)
	if err != nil {
		t.Fatal(err)
	}
	if txid != strings.Repeat("a", 64) {
		t.Fatalf("unexpected txid: %s", txid)
	}
	want := []string{"getblockchaininfo", "decoderawtransaction", "testmempoolaccept", "sendrawtransaction"}
	if strings.Join(*methods, ",") != strings.Join(want, ",") {
		t.Fatalf("RPC sequence = %v, want %v", *methods, want)
	}
}

func TestBroadcastMainnetRawTransactionRejectsBeforeBroadcast(t *testing.T) {
	client, methods := rawBroadcastFixture(t, false, "main")
	if _, err := client.BroadcastMainnetRawTransaction(context.Background(), "0200000001", strings.Repeat("a", 64), 0.1); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("expected mempool rejection, got %v", err)
	}
	if strings.Contains(strings.Join(*methods, ","), "sendrawtransaction") {
		t.Fatalf("rejected transaction must never be broadcast: %v", *methods)
	}

	client, methods = rawBroadcastFixture(t, true, "test")
	if _, err := client.BroadcastMainnetRawTransaction(context.Background(), "0200000001", strings.Repeat("a", 64), 0.1); err == nil || !strings.Contains(err.Error(), "Bitcoin Mainnet") {
		t.Fatalf("expected non-Mainnet refusal, got %v", err)
	}
	if len(*methods) != 1 {
		t.Fatalf("non-Mainnet request must stop before decode/broadcast: %v", *methods)
	}
}

func TestBroadcastMainnetRawTransactionRejectsInvalidHexAndTxID(t *testing.T) {
	client, methods := rawBroadcastFixture(t, true, "main")
	if _, err := client.BroadcastMainnetRawTransaction(context.Background(), "not-hex", strings.Repeat("a", 64), 0.1); err == nil {
		t.Fatal("expected invalid hex rejection")
	}
	if _, err := client.BroadcastMainnetRawTransaction(context.Background(), "0200000001", strings.Repeat("b", 64), 0.1); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("expected txid mismatch rejection, got %v", err)
	}
	if strings.Contains(strings.Join(*methods, ","), "sendrawtransaction") {
		t.Fatalf("invalid transaction must never be broadcast: %v", *methods)
	}
}
