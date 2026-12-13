package main

import (
	"net/http"
	"net/http/httptest"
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
