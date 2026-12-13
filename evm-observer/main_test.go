package main

import (
	"net/http"
	"net/http/httptest"
	"fmt"
	"strings"
	"testing"
)

func TestValidAddress(t *testing.T) {
	valid := "0x1b766a88a0f87412e8e51e540ad88427b8bbc082"
	if !validAddress(valid) { t.Fatal("expected valid EVM address") }
	for _, bad := range []string{
		"", "0x1234", "1b766a88a0f87412e8e51e540ad88427b8bbc082",
		"0xzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz",
	} {
		if validAddress(bad) { t.Fatalf("accepted invalid address %q", bad) }
	}
}

func TestHexHelpers(t *testing.T) {
	if got := hexAmount("0xde0b6b3a7640000"); got != "1000000000000000000" {
		t.Fatalf("unexpected amount: %s", got)
	}
	n, err := hexUint("0x38")
	if err != nil || n != 56 { t.Fatalf("hexUint: got %d, err %v", n, err) }
	if _, err := hexUint("0xnothex"); err == nil { t.Fatal("expected malformed hex error") }
	if got := topicAddress("0x0000000000000000000000001b766a88a0f87412e8e51e540ad88427b8bbc082"); got != "0x1b766a88a0f87412e8e51e540ad88427b8bbc082" {
		t.Fatalf("unexpected topic address: %s", got)
	}
}

func TestTokenAllowlistNormalization(t *testing.T) {
	address := "0x1b766a88a0f87412e8e51e540ad88427b8bbc082"
	got := parseTokens(" " + strings.ToUpper(address) + ", " + address + " ")
	if len(got) != 1 || !got[address] { t.Fatalf("unexpected allowlist: %#v", got) }
}

func TestBearerAuthentication(t *testing.T) {
	called := false
	handler := auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}), "observer-secret")
	for _, tc := range []struct{name, header string; want int}{
		{"missing", "", http.StatusUnauthorized},
		{"wrong", "Bearer wrong", http.StatusUnauthorized},
		{"correct", "Bearer observer-secret", http.StatusNoContent},
	} {
		called = false
		req := httptest.NewRequest(http.MethodGet, "/bridge/evm/status", nil)
		if tc.header != "" { req.Header.Set("Authorization", tc.header) }
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want { t.Errorf("%s: got %d want %d", tc.name, rec.Code, tc.want) }
		if (tc.want == http.StatusNoContent) != called { t.Errorf("%s: handler invocation mismatch", tc.name) }
	}
}

func TestParseHexAmountRejectsMalformedValues(t *testing.T) {
 for _,bad:=range []string{"","0x","0xnope","-0x1"} { if _,err:=parseHexAmount(bad);err==nil { t.Fatalf("accepted malformed quantity %q",bad) } }
 got,err:=parseHexAmount("0xde0b6b3a7640000")
 if err!=nil||got!="1000000000000000000" { t.Fatalf("got %q, err %v",got,err) }
 got,err=parseHexAmount("0x0")
 if err!=nil||got!="0" { t.Fatalf("zero got %q, err %v",got,err) }
}

func TestValidHash(t *testing.T) {
 good:="0xd4e56740f876aef8c010b86a40d5f56745a118d0906a34e69aec8c0db1cb8fa3"
 if !validHash(good) { t.Fatal("expected valid 32-byte hash") }
 for _,bad:=range []string{"","0x1234","zz"+good[2:],"0x"+strings.Repeat("g",64)} {
  if validHash(bad) { t.Fatalf("accepted invalid hash %q",bad) }
 }
}

func TestParseHexAmountRequiresPrefix(t *testing.T) {
 for _,bad:=range []string{"1","abc","0x","0xzz"} {
  if _,err:=parseHexAmount(bad);err==nil { t.Fatalf("accepted malformed quantity %q",bad) }
 }
}
func TestTopicAddressRejectsMalformedHex(t *testing.T) {
 if got:=topicAddress("0x"+strings.Repeat("z",64));got!="" { t.Fatalf("accepted malformed topic: %s",got) }
}

func TestValidateEventIdempotency(t *testing.T) {
 ev:=observation{ID:"1:0xabc:0",Chain:"ethereum",ChainID:1,Kind:"native",TxHash:"0xabc",AmountRaw:"100",State:"observed_confirmed"}
 if err:=validateEventIdempotency(map[string]observation{},[]observation{ev,ev});err!=nil { t.Fatalf("identical duplicate should be idempotent: %v",err) }
 if err:=validateEventIdempotency(map[string]observation{ev.ID:ev},[]observation{ev});err!=nil { t.Fatalf("existing identical event rejected: %v",err) }
 changed:=ev;changed.AmountRaw="200"
 if err:=validateEventIdempotency(map[string]observation{ev.ID:ev},[]observation{changed});err==nil { t.Fatal("conflicting event payload was accepted") }
 changed=ev;changed.AmountRaw="200"
 if err:=validateEventIdempotency(map[string]observation{},[]observation{ev,changed});err==nil { t.Fatal("conflicting duplicate in batch was accepted") }
}

func TestDecorateObservationsBindsGenesisAndAssetIdentity(t *testing.T) {
	contract := "0x1b766a88a0f87412e8e51e540ad88427b8bbc082"
	events := []observation{
		{Kind: "native"},
		{Kind: "erc20", AssetContract: strings.ToUpper(contract)},
	}
	cfg := chainConfig{Name: "ethereum", ID: 1, GenesisHash: "0x" + strings.Repeat("a", 64)}
	decorateObservations(cfg, 64, events)
	for _, ev := range events {
		if ev.NetworkGenesis != cfg.GenesisHash || ev.RequiredConfirmations != 64 {
			t.Fatalf("network identity/finality policy missing: %+v", ev)
		}
		if ev.FinalityMode != "confirmation_count_only_not_consensus_finality" {
			t.Fatalf("observer overstated finality: %s", ev.FinalityMode)
		}
	}
	if events[0].AssetKey != "ethereum:native" {
		t.Fatalf("unexpected native asset key: %s", events[0].AssetKey)
	}
	if events[1].AssetKey != "ethereum:erc20:" + contract {
		t.Fatalf("unexpected token asset key: %s", events[1].AssetKey)
	}
}

func TestEventIDsAreDomainSeparatedByGenesis(t *testing.T) {
	tx := strings.ToLower("0x" + strings.Repeat("b", 64))
	first := fmt.Sprintf("%d:%s:%s:0", 1, "0x"+strings.Repeat("a", 64), tx)
	second := fmt.Sprintf("%d:%s:%s:0", 1, "0x"+strings.Repeat("c", 64), tx)
	if first == second {
		t.Fatal("same chain ID and transaction on different genesis networks collided")
	}
}

func TestParseERC20AmountRequiresExactlyOneUint256Word(t *testing.T) {
 good := "0x" + strings.Repeat("0", 63) + "1"
 if got,err:=parseERC20Amount(good);err!=nil||got!="1" { t.Fatalf("valid uint256: got=%q err=%v",got,err) }
 for _,bad:=range []string{"0x1","0x"+strings.Repeat("0",65),"0x"+strings.Repeat("z",64),"1"+strings.Repeat("0",63)} {
  if _,err:=parseERC20Amount(bad);err==nil { t.Fatalf("accepted malformed ERC-20 amount %q",bad) }
 }
}

func TestEVMEventIDCanonicalizesLogIndexAndNetwork(t *testing.T) {
	cfg := chainConfig{ID: 1, GenesisHash: "0x" + strings.Repeat("a", 64)}
	tx := "0x" + strings.Repeat("b", 64)
	first := evmEventID(cfg, tx, 1)
	second := evmEventID(cfg, strings.ToUpper(tx), 1)
	if first != second { t.Fatal("event identity must ignore hex casing") }
	if first == evmEventID(cfg, tx, 2) { t.Fatal("different log indexes must have different event IDs") }
	other := cfg; other.GenesisHash = "0x" + strings.Repeat("c", 64)
	if first == evmEventID(other, tx, 1) { t.Fatal("different genesis identities must not collide") }
}

func TestRequireSavedCursorHashFailsClosed(t *testing.T) {
	if err := requireSavedCursorHash("ethereum", 12, ""); err == nil { t.Fatal("missing saved tip hash must halt observer") }
	if err := requireSavedCursorHash("ethereum", 12, "0x"+strings.Repeat("a", 64)); err != nil { t.Fatalf("valid saved tip hash rejected: %v", err) }
	if err := requireSavedCursorHash("ethereum", 0, ""); err != nil { t.Fatalf("fresh cursor should not require a saved hash: %v", err) }
}
