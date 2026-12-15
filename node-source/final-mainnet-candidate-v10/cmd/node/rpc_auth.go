package main

import (
	"crypto/subtle"
	"net/http"
)

// authenticatedRPCHandler exposes only liveness and read-only Bitcoin Mainnet
// status without credentials. Every other route, including raw transaction
// broadcast and all mutation endpoints, requires the shared RPC token.
func authenticatedRPCHandler(next http.Handler, token string) http.Handler {
	if token == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		publicReadOnly := r.Method == http.MethodGet &&
			(r.URL.Path == "/health" || r.URL.Path == "/api/v1/bitcoin/mainnet/status")
		if publicReadOnly {
			next.ServeHTTP(w, r)
			return
		}
		provided := []byte(r.Header.Get("x-token"))
		expected := []byte(token)
		if subtle.ConstantTimeCompare(provided, expected) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
