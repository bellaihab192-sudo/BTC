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
	return coreRPCFixtureWithConfirmations(t, chain, unlocked, 6)
}

func coreRPCFixtureWithConfirmations(t *testing.T, chain string, unlocked int64, confirmations int) (*CoreWallet, *[]string) {
	return coreRPCFixtureWithWalletState(t, chain, unlocked, confirmations, true, true)
}

func coreRPCFixtureWithWalletState(t *testing.T, chain string, unlocked int64, confirmations int, spendable, safe bool) (*CoreWallet, *[]string) {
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
		case "listunspent":
			result = []any{map[string]any{"txid":coreTestInput,"vout":0,"confirmations":confirmations,"spendable":spendable,"safe":safe,"amount":0.01}}
		case "gettxout":
			result = map[string]any{"confirmations":confirmations,"value":0.01}
		case "walletcreatefundedpsbt":
			var options map[string]any
			if err:=json.Unmarshal(req.Params[3],&options); err!=nil { t.Errorf("decode options: %v",err) }
			if options["add_inputs"] != false { t.Errorf("PSBT must not add unreserved inputs: %#v",options) }
			if options["fee_rate"] != float64(0.00001) { t.Errorf("fee_rate must be passed as 0.00001 BTC/kvB for 1 sat/vB, got %#v",options["fee_rate"]) }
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

func TestBitcoinCoreFeeRateConversion(t *testing.T) {
	cases := []struct { satPerVByte int64; wantBTCPerKVByte float64 }{
		{1, 0.00001},
		{5, 0.00005},
		{25, 0.00025},
	}
	for _, tc := range cases {
		got := float64(tc.satPerVByte) / 100000.0
		if got != tc.wantBTCPerKVByte {
			t.Errorf("%d sat/vB converted to %g BTC/kvB, want %g", tc.satPerVByte, got, tc.wantBTCPerKVByte)
		}
	}
}

func TestCoreWalletSignsReservedMainnetPSBTWithoutBroadcast(t *testing.T) {
	client,methods:=coreRPCFixture(t,"main",1)
	result,err:=client.SignMainnetPSBT(context.Background(),validCoreSignRequest())
	if err!=nil { t.Fatal(err) }
	if result.Network!="bitcoin-mainnet" || !result.Signed || result.Broadcast || result.TxID=="" || result.RawTxHex!="0200000001" || result.FeeSats!="1000" {
		t.Fatalf("unexpected signed result: %#v",result)
	}
	want:=[]string{"getblockchaininfo","getwalletinfo","listunspent","gettxout","walletcreatefundedpsbt","walletprocesspsbt","finalizepsbt","decoderawtransaction"}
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

func TestCoreWalletRefusesReservedUTXOWithFewerThanSixConfirmations(t *testing.T) {
	client, methods := coreRPCFixtureWithConfirmations(t, "main", 1, 5)
	if _, err := client.SignMainnetPSBT(context.Background(), validCoreSignRequest()); err == nil || !strings.Contains(err.Error(), "fewer than six confirmations") {
		t.Fatalf("expected six-confirmation refusal, got %v", err)
	}
	want := []string{"getblockchaininfo", "getwalletinfo", "listunspent"}
	if strings.Join(*methods, ",") != strings.Join(want, ",") {
		t.Fatalf("PSBT creation must stop before signing: %v", *methods)
	}
}

func TestCoreWalletRefusesUTXOOutsideSpendableReserveWallet(t *testing.T) {
	for _, tc := range []struct {
		name string
		spendable bool
		safe bool
	}{
		{name: "watch-only or non-spendable", spendable: false, safe: true},
		{name: "unsafe wallet output", spendable: true, safe: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, methods := coreRPCFixtureWithWalletState(t, "main", 1, 6, tc.spendable, tc.safe)
			if _, err := client.SignMainnetPSBT(context.Background(), validCoreSignRequest()); err == nil || !strings.Contains(err.Error(), "configured reserve wallet") {
				t.Fatalf("expected reserve-wallet ownership refusal, got %v", err)
			}
			want := []string{"getblockchaininfo", "getwalletinfo", "listunspent"}
			if strings.Join(*methods, ",") != strings.Join(want, ",") {
				t.Fatalf("signing must stop before gettxout/PSBT creation: %v", *methods)
			}
		})
	}
}
