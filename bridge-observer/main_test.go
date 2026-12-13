package main

import (
	"net/http"
	"net/http/httptest"
	"encoding/json"
	"testing"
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
