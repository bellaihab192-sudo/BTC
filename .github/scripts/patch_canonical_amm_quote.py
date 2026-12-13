#!/usr/bin/env python3
from pathlib import Path
import sys

main = Path(sys.argv[1])
src = main.read_text()
if '"strconv"' not in src:
    if '"sort"\n' not in src:
        raise SystemExit("strconv import insertion point not found")
    src = src.replace('"sort"\n', '"sort"\n\t"strconv"\n', 1)

start = '\tmux.HandleFunc("/api/v1/swap/quote", func(w http.ResponseWriter, r *http.Request) {'
end = '\n\tvar mempoolMu sync.Mutex'
if start not in src or end not in src:
    raise SystemExit("swap quote handler anchors not found; refusing to patch")
a = src.index(start)
b = src.index(end, a)
handler = r'''
	mux.HandleFunc("/api/v1/swap/quote", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		poolID := r.URL.Query().Get("pool_id")
		from := r.URL.Query().Get("from")
		amountIn, amountErr := strconv.ParseInt(r.URL.Query().Get("amount_in_base_units"), 10, 64)
		slippageBPS := int64(50)
		if raw := r.URL.Query().Get("slippage_bps"); raw != "" {
			parsed, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				http.Error(w, "invalid slippage_bps", http.StatusBadRequest)
				return
			}
			slippageBPS = parsed
		}
		if poolID == "" || from == "" || amountErr != nil || amountIn <= 0 {
			http.Error(w, "pool_id, from asset id, and positive amount_in_base_units are required", http.StatusBadRequest)
			return
		}
		registration, ok := c.AMMPools[poolID]
		if !ok {
			http.Error(w, "canonical AMM pool not found", http.StatusNotFound)
			return
		}
		views, err := c.AMMReservesChecked()
		if err != nil {
			http.Error(w, "canonical AMM reserve state failed validation", http.StatusServiceUnavailable)
			return
		}
		var view *core.AMMReserveView
		for i := range views {
			if views[i].PoolID == poolID {
				view = &views[i]
				break
			}
		}
		if view == nil || view.Reserve0 <= 0 || view.Reserve1 <= 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "unfunded_pool", "pool_id": poolID, "execution_available": false})
			return
		}
		quote, err := amm.QuoteExactIn(amm.Pool{
			ID: registration.ID, Asset0: registration.Asset0, Asset1: registration.Asset1,
			Reserve0: view.Reserve0, Reserve1: view.Reserve1, FeeBPS: registration.FeeBPS,
			StateSource: "canonical_tagged_utxos",
		}, from, amountIn, slippageBPS)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "indicative_onchain_quote", "network_id": core.NetworkID,
			"height": len(c.Blocks) - 1, "tip_hash": c.Blocks[len(c.Blocks)-1].Hash,
			"state_source": "canonical_tagged_utxos", "quote": quote,
			"execution_available": false,
			"execution_reason": "Read-only quote only. Current pool_swap consensus requires the reserve-owner signature for every reserve UTXO; no safe automated reserve signer or permissionless pool script is deployed.",
		})
	})
'''
main.write_text(src[:a] + handler + src[b:])
print("canonical AMM quote endpoint installed (read-only; execution remains disabled)")
