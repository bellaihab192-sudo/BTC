package main

import (
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"bitcoin-core-v3/internal/amm"
	"bitcoin-core-v3/internal/core"
	"bitcoin-core-v3/internal/market"
	"bitcoin-core-v3/internal/p2p"
	"bitcoin-core-v3/internal/store"
	"bitcoin-core-v3/internal/wallet"
)

//go:embed web/swap.html web/wallet.html
var webFiles embed.FS

func persistMempoolLocked(path string, mempool map[string]core.Transaction) error {
	txs := make([]core.Transaction, 0, len(mempool))
	for _, tx := range mempool {
		txs = append(txs, tx)
	}
	return store.SaveMempool(path, txs)
}

func main() {
	data := flag.String("data", "./data", "node data directory")
	listen := flag.String("listen", "127.0.0.1:8338", "P2P listen address")
	rpc := flag.String("rpc", "127.0.0.1:8081", "HTTP RPC listen address")
	peer := flag.String("peer", "", "optional peer to sync from")
	newWallet := flag.String("new-wallet", "", "create wallet file and exit")
	flag.Parse()
	if *newWallet != "" {
		w, e := wallet.New()
		if e != nil {
			log.Fatal(e)
		}
		if e = w.Save(*newWallet); e != nil {
			log.Fatal(e)
		}
		log.Printf("wallet address: %s", w.Address)
		return
	}
	if e := os.MkdirAll(*data, 0700); e != nil {
		log.Fatal(e)
	}
	chainPath := filepath.Join(*data, "chain.json")
	c, e := store.Load(chainPath, 12)
	if e != nil {
		log.Fatal(e)
	}
	ammEngine, e := amm.LoadEngine(filepath.Join(*data, "amm-state.json"))
	if e != nil {
		log.Fatalf("load AMM development snapshot: %v", e)
	}
	var mu sync.Mutex
	save := func() {
		mu.Lock()
		defer mu.Unlock()
		if e := store.Save(chainPath, c); e != nil {
			log.Printf("save: %v", e)
		}
	}
	node := p2p.New(*listen, c, save)
	if e = node.Listen(); e != nil {
		log.Fatal(e)
	}
	if *peer != "" {
		if e = node.Sync(*peer); e != nil {
			log.Printf("initial peer sync: %v", e)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/amm/pools", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		pools := make([]core.AMMPoolRegistration, 0, len(c.AMMPools))
		for _, pool := range c.AMMPools {
			pools = append(pools, pool)
		}
		sort.Slice(pools, func(i, j int) bool { return pools[i].ID < pools[j].ID })
		_ = json.NewEncoder(w).Encode(map[string]any{
			"network_id": core.NetworkID, "height": len(c.Blocks) - 1,
			"tip_hash": c.Blocks[len(c.Blocks)-1].Hash, "pools": pools,
			"state_source": "canonical_block_replay",
			"warning":      "Pool registration is consensus-derived metadata only; it does not prove funded reserves or enable swaps",
		})
	})
	mux.HandleFunc("/api/v1/amm/reserves", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"network_id": core.NetworkID, "height": len(c.Blocks) - 1,
			"tip_hash":          c.Blocks[len(c.Blocks)-1].Hash,
			"reserves":          c.AMMReserves(),
			"state_source":      "canonical_tagged_utxo_scan",
			"lp_shares_enabled": false,
			"swaps_enabled":     false,
			"warning":           "Only consensus-locked reserve UTXOs are reported; this endpoint does not imply LP ownership, pricing, swap execution, or external bridge backing",
		})
	})
	mux.HandleFunc("/api/v1/amm/state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"network_id":           core.NetworkID,
			"height":               len(c.Blocks) - 1,
			"tip_hash":             c.Blocks[len(c.Blocks)-1].Hash,
			"pools":                ammEngine.Pools(),
			"state_source":         "checksummed_local_development_snapshot",
			"consensus_integrated": false,
			"execution_available":  false,
			"warning":              "AMM snapshot is local development data, not consensus state or proof of funded on-chain reserves",
		})
	})
	// Same-origin swap website. A quote is never fabricated: executable routes
	// require a consensus-verified external asset and real funded market.
	mux.HandleFunc("/swap", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		page, err := webFiles.ReadFile("web/swap.html")
		if err != nil {
			http.Error(w, "swap page unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("/wallet", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		page, err := webFiles.ReadFile("web/wallet.html")
		if err != nil {
			http.Error(w, "wallet page unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("/api/v1/wallet/balance", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		a := r.URL.Query().Get("address")
		if !strings.HasPrefix(a, core.AddressPrefix) || len(a) != len(core.AddressPrefix)+64 {
			http.Error(w, "invalid BTC address", http.StatusBadRequest)
			return
		}
		utxos := c.FindAssetUTXOs(a, core.AssetID)
		json.NewEncoder(w).Encode(map[string]any{"network_id": core.NetworkID, "address": a, "balance_satoshi": c.Balance(a), "spendable_balance_satoshi": c.SpendableBalance(a), "coinbase_maturity": core.CoinbaseMaturity, "utxos": utxos, "height": len(c.Blocks) - 1, "status": "node_view_unconfirmed_mempool_excluded"})
	})
	mux.HandleFunc("/api/v1/wallet/assets", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		address := r.URL.Query().Get("address")
		if !strings.HasPrefix(address, core.AddressPrefix) || len(address) != len(core.AddressPrefix)+64 {
			http.Error(w, "invalid BTC address", http.StatusBadRequest)
			return
		}
		balances := map[string]int64{}
		for _, u := range c.FindUTXOs(address) {
			balances[u.Output.OutputAssetID()] += u.Output.Value
		}
		assets := make([]map[string]any, 0, len(balances))
		for id, amount := range balances {
			assets = append(assets, map[string]any{"asset_id": id, "balance_base_units": amount})
		}
		json.NewEncoder(w).Encode(map[string]any{"network_id": core.NetworkID, "address": address, "height": len(c.Blocks) - 1, "assets": assets, "status": "confirmed_utxo_balances_no_external_asset_registry"})
	})
	mux.HandleFunc("/api/v1/swap/assets", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(map[string]any{
			"network_id":   core.NetworkID,
			"native_asset": map[string]any{"symbol": core.Symbol, "asset_id": core.AssetID, "decimals": 8, "supported": true},
			"assets": []map[string]any{
				{"symbol": "BTC", "name": "BTC native asset", "network": "BTC Mainnet", "supported": true},
				{"symbol": "ETH", "name": "Ether", "network": "Ethereum", "supported": false, "reason": "verified bridge and funded BTC/ETH pool not deployed"},
				{"symbol": "USDT", "name": "Tether USD", "network": "Multiple networks", "supported": false, "reason": "network-specific verification and funded pool not deployed"},
				{"symbol": "USDC", "name": "USD Coin", "network": "Multiple networks", "supported": false, "reason": "network-specific verification and funded pool not deployed"},
				{"symbol": "BNB", "name": "BNB", "network": "BNB Chain", "supported": false, "reason": "verified bridge and funded BTC/BNB pool not deployed"},
				{"symbol": "SOL", "name": "Solana", "network": "Solana", "supported": false, "reason": "verified bridge and funded BTC/SOL pool not deployed"},
				{"symbol": "XRP", "name": "XRP", "network": "XRP Ledger", "supported": false, "reason": "verified bridge and funded BTC/XRP pool not deployed"},
			},
			"executable_markets": []any{},
			"status":             "swap_ui_preview_no_verified_external_markets",
		})
	})
	mux.HandleFunc("/api/v1/swap/quote", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
		if from == "" || to == "" || from == to {
			http.Error(w, "distinct from and to assets are required", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]any{"status": "no_executable_route", "from": from, "to": to, "reason": "No consensus-verified cross-chain adapter and no funded on-chain market for this pair. No quote or price is fabricated."})
	})
	var mempoolMu sync.Mutex
	mempool := map[string]core.Transaction{}
	mempoolPath := filepath.Join(*data, "mempool.json")
	errInputReserved := errors.New("input already reserved by pending transaction")
	// Every inbound P2P transaction is validated against the current chain and
	// pending-input reservations before it can enter this node's mempool.
	acceptPending := func(tx core.Transaction) error {
		if err := c.ValidateTransaction(tx); err != nil {
			return err
		}
		mempoolMu.Lock()
		defer mempoolMu.Unlock()
		if _, exists := mempool[tx.ID]; exists {
			return nil
		}
		spent := make(map[string]bool)
		for _, pending := range mempool {
			for _, in := range pending.Inputs {
				spent[core.Key(in.Previous)] = true
			}
		}
		for _, in := range tx.Inputs {
			if spent[core.Key(in.Previous)] {
				return errInputReserved
			}
		}
		mempool[tx.ID] = tx
		if err := persistMempoolLocked(mempoolPath, mempool); err != nil {
			delete(mempool, tx.ID)
			return err
		}
		return nil
	}
	node.OnTransaction = acceptPending
	// Pending transactions are untrusted persisted candidates: revalidate each
	// against the rebuilt chain and reject invalid or conflicting entries.
	if saved, loadErr := store.LoadMempool(mempoolPath); loadErr != nil {
		log.Printf("discarding unreadable mempool: %v", loadErr)
	} else {
		for _, tx := range saved {
			if err := acceptPending(tx); err != nil {
				log.Printf("discarding stale mempool tx %s: %v", tx.ID, err)
			}
		}
		mempoolMu.Lock()
		if err := persistMempoolLocked(mempoolPath, mempool); err != nil {
			log.Printf("persist validated mempool: %v", err)
		}
		mempoolMu.Unlock()
	}
	// Reconcile pending transactions after a validated chain reorganization:
	// remove transactions now confirmed on the adopted branch, then revalidate
	// transactions orphaned from the old branch against the new UTXO state.
	node.OnReorg = func(orphaned, attached []core.Transaction) {
		mempoolMu.Lock()
		defer mempoolMu.Unlock()
		candidates := make([]core.Transaction, 0, len(mempool)+len(orphaned))
		seen := make(map[string]bool)
		for id, tx := range mempool {
			if !seen[id] {
				candidates = append(candidates, tx)
				seen[id] = true
			}
		}
		for _, tx := range orphaned {
			if !seen[tx.ID] {
				candidates = append(candidates, tx)
				seen[tx.ID] = true
			}
		}
		confirmed := make(map[string]bool, len(attached))
		for _, tx := range attached {
			confirmed[tx.ID] = true
		}
		mempool = make(map[string]core.Transaction)
		reserved := make(map[string]bool)
		for _, tx := range candidates {
			if confirmed[tx.ID] || c.ValidateTransaction(tx) != nil {
				continue
			}
			conflict := false
			for _, in := range tx.Inputs {
				if reserved[core.Key(in.Previous)] {
					conflict = true
					break
				}
			}
			if conflict {
				continue
			}
			mempool[tx.ID] = tx
			for _, in := range tx.Inputs {
				reserved[core.Key(in.Previous)] = true
			}
		}
		if err := persistMempoolLocked(mempoolPath, mempool); err != nil {
			log.Printf("persist mempool after reorg: %v", err)
		}
	}
	mux.HandleFunc("/api/v1/market/summary", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(market.Build(c))
	})
	mux.HandleFunc("/api/v1/market/holders", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(market.Holders(c, 100))
	})
	// Exchange-readable native BTC reserves, derived only from consensus UTXOs.
	mux.HandleFunc("/api/v1/liquidity/reserves", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		reserves := c.LiquidityReserves()
		var total int64
		for _, amount := range reserves {
			total += amount
		}
		json.NewEncoder(w).Encode(map[string]any{"asset": core.Symbol, "unit": "satoshi", "height": len(c.Blocks) - 1, "tip_hash": c.Blocks[len(c.Blocks)-1].Hash, "total_native_reserve": total, "pools": reserves})
	})
	mux.HandleFunc("/api/v1/market/pools", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"asset": core.Symbol, "reserve_source": "consensus_utxo_set", "height": len(c.Blocks) - 1, "tip_hash": c.Blocks[len(c.Blocks)-1].Hash, "pools": c.LiquidityPools()})
	})
	mux.HandleFunc("/api/v1/liquidity/pool", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		id := r.URL.Query().Get("id")
		if id == "" {
			http.Error(w, "pool id required", http.StatusBadRequest)
			return
		}
		for _, pool := range c.LiquidityPools() {
			if pool.PoolID == id {
				json.NewEncoder(w).Encode(map[string]any{"height": len(c.Blocks) - 1, "tip_hash": c.Blocks[len(c.Blocks)-1].Hash, "pool": pool})
				return
			}
		}
		http.Error(w, "pool not found", http.StatusNotFound)
	})
	mux.HandleFunc("/api/v1/liquidity/owners", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		id := r.URL.Query().Get("pool_id")
		if id == "" {
			http.Error(w, "pool_id required", http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"asset": core.Symbol, "pool_id": id, "height": len(c.Blocks) - 1, "tip_hash": c.Blocks[len(c.Blocks)-1].Hash, "ownership_model": "address_bound_native_reserve", "owners": c.LiquidityOwners(id)})
	})
	mux.HandleFunc("/api/v1/liquidity/positions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		id := r.URL.Query().Get("pool_id")
		if id == "" {
			http.Error(w, "pool_id required", http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"asset": core.Symbol, "pool_id": id, "height": len(c.Blocks) - 1, "tip_hash": c.Blocks[len(c.Blocks)-1].Hash, "position_model": "derived_non_transferable_proportional_reserve_view", "share_scale": core.Unit, "positions": c.LiquidityPositions(id)})
	})
	mux.HandleFunc("/api/v1/liquidity/utxos", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		id := r.URL.Query().Get("pool_id")
		if id == "" {
			http.Error(w, "pool_id required", http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"asset": core.Symbol, "pool_id": id, "height": len(c.Blocks) - 1, "tip_hash": c.Blocks[len(c.Blocks)-1].Hash, "utxos": c.LiquidityUTXOs(id)})
	})
	mux.HandleFunc("/api/v1/market/price", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]string{"status": "unavailable", "reason": "native BTC reserve accounting is available; USD price requires a real traded quote market"})
	})
	mux.HandleFunc("/api/v1/network/identity", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"chain_id": core.NetworkID, "asset_id": core.AssetID, "symbol": core.Symbol,
			"address_prefix": core.AddressPrefix, "decimals": 8, "max_supply_base_units": core.MaxSupply,
			"halving_interval_blocks": core.HalvingInterval, "proof_of_work": "double_sha256",
			"genesis_hash": c.Blocks[0].Hash, "network_status": "mainnet_candidate_not_deployed",
		})
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"status": "development-node-ok"})
	})
	mux.HandleFunc("/chain", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(c) })
	mux.HandleFunc("/balance", func(w http.ResponseWriter, r *http.Request) {
		a := r.URL.Query().Get("address")
		json.NewEncoder(w).Encode(map[string]int64{"balance_satoshi": c.Balance(a)})
	})
	mux.HandleFunc("/utxos", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(c.FindUTXOs(r.URL.Query().Get("address")))
	})
	mux.HandleFunc("/tx", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST required", 405)
			return
		}
		var tx core.Transaction
		if json.NewDecoder(r.Body).Decode(&tx) != nil {
			http.Error(w, "invalid JSON", 400)
			return
		}
		if len(tx.Inputs) == 0 || len(tx.Outputs) == 0 {
			http.Error(w, "transaction needs inputs and outputs", http.StatusBadRequest)
			return
		}
		if e := acceptPending(tx); e != nil {
			if errors.Is(e, errInputReserved) {
				http.Error(w, "input already reserved by pending transaction", http.StatusConflict)
			} else {
				http.Error(w, e.Error(), http.StatusBadRequest)
			}
			return
		}
		relay := node.BroadcastTransaction(tx)
		w.Header().Set("Content-Type", "application/json")
		if relay.AcceptedPeers > 0 {
			json.NewEncoder(w).Encode(map[string]any{
				"status": "accepted_and_acknowledged_by_peers",
				"txid": tx.ID,
				"local_mempool": "accepted",
				"relay": relay,
				"recipient_pending": "available_after_peer_acceptance",
			})
			return
		}
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]any{
			"status": "accepted_locally_relay_unconfirmed",
			"txid": tx.ID,
			"local_mempool": "accepted",
			"relay": relay,
			"warning": "Do not treat this as delivered to the recipient; no peer acknowledged acceptance.",
		})
	})
	mux.HandleFunc("/api/v1/wallet/history", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		a := r.URL.Query().Get("address")
		if !strings.HasPrefix(a, core.AddressPrefix) || len(a) != len(core.AddressPrefix)+64 {
			http.Error(w, "invalid BTC address", http.StatusBadRequest)
			return
		}
		mempoolMu.Lock()
		pending := make([]core.Transaction, 0, len(mempool))
		for _, tx := range mempool {
			pending = append(pending, tx)
		}
		mempoolMu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"network_id": core.NetworkID, "address": a, "height": len(c.Blocks) - 1, "transactions": c.WalletHistory(a, pending)})
	})
	mux.HandleFunc("/api/v1/tx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		id := r.URL.Query().Get("txid")
		if id == "" {
			http.Error(w, "txid required", http.StatusBadRequest)
			return
		}
		for _, block := range c.Blocks {
			for _, tx := range block.Transactions {
				if tx.ID == id {
					json.NewEncoder(w).Encode(map[string]any{"status": "confirmed", "height": block.Height, "block_hash": block.Hash, "transaction": tx})
					return
				}
			}
		}
		mempoolMu.Lock()
		tx, ok := mempool[id]
		mempoolMu.Unlock()
		if ok {
			json.NewEncoder(w).Encode(map[string]any{"status": "pending", "transaction": tx})
			return
		}
		http.Error(w, "transaction not found", http.StatusNotFound)
	})
	mux.HandleFunc("/mempool", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		mempoolMu.Lock()
		txs := make([]core.Transaction, 0, len(mempool))
		for _, tx := range mempool {
			txs = append(txs, tx)
		}
		mempoolMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"count": len(txs), "transactions": txs, "status": "local_node_mempool"})
	})
	mux.HandleFunc("/api/v1/node/mempool", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		mempoolMu.Lock()
		count := len(mempool)
		mempoolMu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"count": count, "persistence": "disk", "file": "mempool.json", "validation_on_restart": true, "network_status": "candidate_node"})
	})
	mux.HandleFunc("/mine", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST required", 405)
			return
		}
		mempoolMu.Lock()
		txs := make([]core.Transaction, 0, len(mempool))
		for _, tx := range mempool {
			txs = append(txs, tx)
		}
		mempoolMu.Unlock()
		b, e := c.Mine(r.URL.Query().Get("address"), txs)
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		mempoolMu.Lock()
		for _, tx := range b.Transactions[1:] {
			delete(mempool, tx.ID)
		}
		_ = persistMempoolLocked(mempoolPath, mempool)
		mempoolMu.Unlock()
		save()
		node.Broadcast()
		json.NewEncoder(w).Encode(b)
	})
	mux.HandleFunc("/peer", func(w http.ResponseWriter, r *http.Request) {
		a := r.URL.Query().Get("address")
		if a == "" {
			http.Error(w, "address required", 400)
			return
		}
		if e := node.Sync(a); e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"status": "synced"})
	})
	log.Printf("P2P %s; RPC %s", *listen, *rpc)
	log.Fatal(http.ListenAndServe(*rpc, mux))
}
