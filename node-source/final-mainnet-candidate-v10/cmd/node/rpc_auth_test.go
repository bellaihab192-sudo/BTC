package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthenticatedRPCHandler(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := authenticatedRPCHandler(next, "test-secret")

	tests := []struct {
		name   string
		method string
		path   string
		token  string
		want   int
	}{
		{"health is public read only", http.MethodGet, "/health", "", http.StatusNoContent},
		{"bitcoin status is public read only", http.MethodGet, "/api/v1/bitcoin/mainnet/status", "", http.StatusNoContent},
		{"bitcoin status mutation is protected", http.MethodPost, "/api/v1/bitcoin/mainnet/status", "", http.StatusUnauthorized},
		{"bitcoin raw broadcast is protected", http.MethodPost, "/api/v1/bitcoin/mainnet/broadcast", "", http.StatusUnauthorized},
		{"bitcoin raw broadcast accepts valid token", http.MethodPost, "/api/v1/bitcoin/mainnet/broadcast", "test-secret", http.StatusNoContent},
		{"native transaction submission is protected", http.MethodPost, "/tx", "", http.StatusUnauthorized},
		{"mining start is protected", http.MethodPost, "/api/v1/mining/start", "", http.StatusUnauthorized},
		{"peer synchronization is protected", http.MethodGet, "/peer", "", http.StatusUnauthorized},
		{"wrong token is rejected", http.MethodGet, "/chain", "wrong-secret", http.StatusUnauthorized},
		{"valid token permits private route", http.MethodGet, "/chain", "test-secret", http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			if tt.token != "" {
				req.Header.Set("x-token", tt.token)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestAuthenticatedRPCHandlerWithoutTokenIsLoopbackDevelopmentMode(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := authenticatedRPCHandler(next, "")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/bitcoin/mainnet/broadcast", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d in tokenless loopback development mode", rec.Code, http.StatusNoContent)
	}
}
