package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"encoding/json"
	"testing"
	"time"
)

func TestAmountToSatsUsesExactIntegerBaseUnits(t *testing.T) {
	cases := []struct {
		input string
		want int64
	}{
		{"0", 0},
		{"0.00000001", 1},
		{"1.23456789", 123456789},
		{"21000000.00000000", 2100000000000000},
	}
	for _, tc := range cases {
		got, err := amountToSats(json.Number(tc.input))
		if err != nil { t.Fatalf("%s: unexpected error: %v", tc.input, err) }
		if got != tc.want { t.Fatalf("%s: got %d sats, want %d", tc.input, got, tc.want) }
	}
}

func TestAmountToSatsRejectsInvalidPrecisionAndRange(t *testing.T) {
	for _, input := range []string{"-0.1", "0.000000001", "1.2.3", "999999999999999999999999"} {
		if _, err := amountToSats(json.Number(input)); err == nil {
			t.Errorf("expected %q to be rejected", input)
		}
	}
}


func TestRPCClientUsesQuickNodeTokenHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-token"); got != "quicknode-test-token" {
			t.Errorf("x-token = %q, want configured token", got)
		}
		if _, _, ok := r.BasicAuth(); ok {
			t.Error("QuickNode token mode must not send Basic Auth")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":{"ok":true},"error":null}`))
	}))
	defer server.Close()

	client := rpcClient{url: server.URL, token: "quicknode-test-token", client: server.Client()}
	var result struct { OK bool `json:"ok"` }
	if err := client.call(context.Background(), "getblockchaininfo", []any{}, &result); err != nil {
		t.Fatalf("RPC call failed: %v", err)
	}
	if !result.OK { t.Fatal("RPC result was not decoded") }
}

func TestBearerAuthorization(t *testing.T) {
	handler := authorized(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), "test-secret")

	for _, tc := range []struct {
		header string
		want int
	}{
		{"Bearer test-secret", http.StatusNoContent},
		{"Bearer wrong", http.StatusUnauthorized},
		{"", http.StatusUnauthorized},
	} {
		req := httptest.NewRequest(http.MethodGet, "/bridge/btc/status", nil)
		if tc.header != "" { req.Header.Set("Authorization", tc.header) }
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want { t.Errorf("header %q: got status %d, want %d", tc.header, rec.Code, tc.want) }
	}
}


func TestRPCBackoffPausesOnQuotaExhaustion(t *testing.T) {
	got := nextRPCBackoffForError(30*time.Second, errors.New("Bitcoin RPC HTTP status 429"))
	if got != 6*time.Hour { t.Fatalf("429 backoff = %s, want 6h", got) }
}

func TestRPCBackoffStillExponentialForOtherErrors(t *testing.T) {
	got := nextRPCBackoffForError(30*time.Second, errors.New("connection reset"))
	if got != time.Minute { t.Fatalf("transient backoff = %s, want 1m", got) }
}
