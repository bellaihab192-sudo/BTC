package main

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// authenticatedRPCHandler leaves the public website, read-only explorer APIs,
// and signature-validated native transaction submission available to wallets.
// Administrative operations and external Bitcoin Mainnet broadcast require
// the operator RPC token; that token must never be embedded in browser code.
func authenticatedRPCHandler(next http.Handler, token string) http.Handler {
	if token == "" {
		return next
	}
	publicReadOnly := map[string]bool{
		"/": true, "/swap": true, "/wallet": true, "/health": true,
		"/chain": true, "/balance": true, "/utxos": true, "/mempool": true,
		"/api/v1/gross-chain/status": true, "/api/v1/gross-chain/events": true,
		"/api/v1/bitcoin/mainnet/status": true,
		"/api/v1/amm/pools": true, "/api/v1/amm/reserves": true, "/api/v1/amm/state": true,
		"/api/v1/swap/assets": true, "/api/v1/swap/quote": true,
		"/api/v1/wallet/balance": true, "/api/v1/wallet/assets": true, "/api/v1/wallet/history": true,
		"/api/v1/market/summary": true, "/api/v1/market/holders": true, "/api/v1/market/pools": true, "/api/v1/market/price": true,
		"/api/v1/liquidity/reserves": true, "/api/v1/liquidity/pool": true,
		"/api/v1/liquidity/owners": true, "/api/v1/liquidity/positions": true, "/api/v1/liquidity/utxos": true,
		"/api/v1/network/identity": true, "/api/v1/tx": true, "/api/v1/node/mempool": true,
		"/api/v1/mining/status": true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		public := (r.Method == http.MethodGet && publicReadOnly[r.URL.Path]) ||
			(r.Method == http.MethodPost && r.URL.Path == "/tx")
		if public {
			next.ServeHTTP(w, r)
			return
		}
		provided := []byte(strings.TrimSpace(r.Header.Get("x-token")))
		expected := []byte(token)
		if subtle.ConstantTimeCompare(provided, expected) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
