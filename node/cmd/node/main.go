package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"bitcoin-core-v3/internal/amm"
	"bitcoin-core-v3/internal/bitcoinrpc"
	"bitcoin-core-v3/internal/bridgejournal"
	"bitcoin-core-v3/internal/core"
	"bitcoin-core-v3/internal/market"
	"bitcoin-core-v3/internal/p2p"
	"bitcoin-core-v3/internal/store"
	"bitcoin-core-v3/internal/wallet"
	"bitcoin-core-v3/internal/withdrawal"
)

//go:embed web/index.html web/swap.html web/wallet.html
var webFiles embed.FS

func persistMempoolLocked(path string, mempool map[string]core.Transaction) error {
	txs := make([]core.Transaction, 0, len(mempool))
	for _, tx := range mempool {
		txs = append(txs, tx)
	}
	return store.SaveMempool(path, txs)
}

func bitcoinMainnetBroadcastEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("BITCOIN_MAINNET_BROADCAST_ENABLED")), "true")
}

type walletSendRateWindow struct {
	started time.Time
	count   int
}

var walletSendRateMu sync.Mutex
var walletSendRateByIP = map[string]walletSendRateWindow{}

// walletSpendableUTXOs returns only ordinary native-wallet outputs that are mature
// at the next candidate height and are not already reserved by the local mempool.
// Reserve-tagged UTXOs are deliberately excluded from ordinary wallet spending.
func walletSpendableUTXOs(utxos []core.UTXO, reserved map[string]bool, nextHeight uint64) ([]core.UTXO, int64) {
	spendable := make([]core.UTXO, 0, len(utxos))
	var total int64
	for _, u := range utxos {
		if reserved[core.Key(u.Outpoint)] || u.Output.PoolID != "" || u.Output.AMMReservePoolID != "" || u.Output.LPTokenPoolID != "" {
			continue
		}
		if u.Coinbase && (nextHeight < u.Height || nextHeight-u.Height < core.CoinbaseMaturity) {
			continue
		}
		if u.Output.Value <= 0 || total > int64(^uint64(0)>>1)-u.Output.Value {
			continue
		}
		spendable = append(spendable, u)
		total += u.Output.Value
	}
	return spendable, total
}

func allowWalletSend(remoteAddr string, tx core.Transaction) bool {
	ip, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		ip = remoteAddr
	}
	now := time.Now()
	walletSendRateMu.Lock()
	defer walletSendRateMu.Unlock()
	for key, window := range walletSendRateByIP {
		if now.Sub(window.started) >= time.Minute {
			delete(walletSendRateByIP, key)
		}
	}
	// Railway's internal proxy makes every browser appear to come from the
	// same service address. Prefer the signed input public key so one wallet
	// cannot consume the submission quota of every other wallet.
	key := ip
	if len(tx.Inputs) > 0 && tx.Inputs[0].PublicKey != "" {
		key = "pub:" + tx.Inputs[0].PublicKey
	}
	window := walletSendRateByIP[key]
	if window.started.IsZero() || now.Sub(window.started) >= time.Minute {
		window = walletSendRateWindow{started: now}
	}
	if window.count >= 20 {
		walletSendRateByIP[key] = window
		return false
	}
	window.count++
	walletSendRateByIP[key] = window
	return true
}

var withdrawalRateMu sync.Mutex
var withdrawalRateByIP = map[string]walletSendRateWindow{}

func allowWithdrawalRequest(remoteAddr string) bool {
	ip, _, err := net.SplitHostPort(remoteAddr)
	if err != nil { ip = remoteAddr }
	now := time.Now()
	withdrawalRateMu.Lock()
	defer withdrawalRateMu.Unlock()
	window := withdrawalRateByIP[ip]
	if window.started.IsZero() || now.Sub(window.started) >= time.Minute {
		window = walletSendRateWindow{started: now}
	}
	if window.count >= 10 { withdrawalRateByIP[ip] = window; return false }
	window.count++
	withdrawalRateByIP[ip] = window
	return true
}


// V31 Mainnet keeps the consensus network identifier used by the V31 wallet
// and historical chain data. The software release version (V31) is distinct
// from this stable chain identifier.
const canonicalV31NetworkID = "btc-mainnet-v10"

// Canonical V31 Mainnet Genesis, pinned to the same value used by the V31
// Android read-only identity gate and the deterministic node Genesis.
const canonicalV31GenesisHash = "bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31"

func networkStatusForNode(networkID string, status p2p.Status, expectedGenesisHash string) string {
	if networkID != canonicalV31NetworkID || core.NetworkID != canonicalV31NetworkID ||
		expectedGenesisHash != canonicalV31GenesisHash ||
		status.GenesisHash != canonicalV31GenesisHash ||
		status.TipHash == "" ||
		status.ActivePeerCount < 1 ||
		status.SynchronizedPeerCount < 1 {
		return "mainnet_verification_required"
	}
	return "mainnet_active"
}

func nativeReserveSignerEnabled(status p2p.Status, expectedGenesisHash string) bool {
	return networkStatusForNode(core.NetworkID, status, expectedGenesisHash) == "mainnet_active"
}

func main() {
	data := flag.String("data", "./data", "node data directory")
	listen := flag.String("listen", "0.0.0.0:8338", "P2P listen address")
	advertise := flag.String("advertise", os.Getenv("P2P_ADVERTISE_ADDR"), "public P2P address announced to peers (or P2P_ADVERTISE_ADDR)")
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
	if *advertise != "" {
		node.SetAdvertiseAddr(*advertise)
	}
	if e = node.Listen(); e != nil {
		log.Fatal(e)
	}
	if *peer != "" {
		if e = node.Sync(*peer); e != nil {
			log.Printf("initial peer sync: %v", e)
		}
	}
	if *peer != "" {
		node.MaintainPeer(*peer, 15*time.Second)
	}
	journal, err := bridgejournal.Open(filepath.Join(*data, "gross-chain-journal.json"), core.NetworkID, c.Blocks[0].Hash)
	if err != nil {
		log.Fatalf("open GROSS CHAIN event journal: %v", err)
	}

	// Optional read-only Bitcoin Mainnet observer ingestion. This records
	// verified observations only; it never creates spendable local-chain credit.
	observerURL := strings.TrimSpace(os.Getenv("BTC_OBSERVER_URL"))
	if observerURL != "" {
		observerToken := strings.TrimSpace(os.Getenv("BTC_OBSERVER_API_TOKEN"))
		if observerToken == "" {
			log.Printf("GROSS CHAIN observer sync disabled: BTC_OBSERVER_API_TOKEN is missing")
		} else if err := bridgejournal.StartBitcoinObserverSync(context.Background(), journal, core.NetworkID, c.Blocks[0].Hash, observerURL, observerToken); err != nil {
			log.Printf("GROSS CHAIN observer sync disabled: %v", err)
		}
	}
	mux := http.NewServeMux()
	var mempoolMu sync.Mutex
	mempool := map[string]core.Transaction{}
	mempoolPath := filepath.Join(*data, "mempool.json")
	errInputReserved := errors.New("input already reserved by pending transaction")
	mux.HandleFunc("/api/v1/withdrawal/networks", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet { http.Error(w, "GET required", http.StatusMethodNotAllowed); return }
		_ = json.NewEncoder(w).Encode(map[string]any{"networks": withdrawal.Networks(), "execution_enabled": false, "note": "Preflight registry only. No exchange deposit is initiated or represented as confirmed."})
	})
	mux.HandleFunc("/api/v1/withdrawal/validate", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost { http.Error(w, "POST required", http.StatusMethodNotAllowed); return }
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		dec := json.NewDecoder(r.Body); dec.DisallowUnknownFields()
		var request withdrawal.Request
		if err := dec.Decode(&request); err != nil { http.Error(w, "invalid withdrawal request", http.StatusBadRequest); return }
		request = withdrawal.NormalizeRequest(request)
		if err := withdrawal.Validate(request); err != nil { http.Error(w, err.Error(), http.StatusBadRequest); return }
		var selected *withdrawal.Network
		for _, network := range withdrawal.Networks() { if network.ID == request.NetworkID { n := network; selected = &n; break } }
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "preflight_validated_not_submitted", "exchange": request.Exchange,
			"network": selected, "asset": request.Asset, "address": request.Address,
			"amount_base_units": request.AmountBaseUnits, "idempotency_key": request.IdempotencyKey,
			"execution_enabled": false,
			"next_requirement": "A verified network-specific signer, broadcaster, finality observer, and exchange deposit-network mapping must be configured before any withdrawal can be submitted.",
		})
	})
	mux.HandleFunc("/api/v1/withdrawal/intents", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodGet {
			if !allowWithdrawalRequest(r.RemoteAddr) { http.Error(w, "withdrawal preflight rate limit exceeded", http.StatusTooManyRequests); return }
			intent, err := withdrawal.GetIntent(*data, r.URL.Query().Get("id"))
			if err != nil { http.Error(w, "withdrawal intent not found", http.StatusNotFound); return }
			_ = json.NewEncoder(w).Encode(map[string]any{"intent": intent, "funds_moved": false})
			return
		}
		if r.Method != http.MethodPost { http.Error(w, "GET or POST required", http.StatusMethodNotAllowed); return }
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		dec := json.NewDecoder(r.Body); dec.DisallowUnknownFields()
		var request withdrawal.Request
		if err := dec.Decode(&request); err != nil { http.Error(w, "invalid withdrawal request", http.StatusBadRequest); return }
		if !allowWithdrawalRequest(r.RemoteAddr) { http.Error(w, "withdrawal preflight rate limit exceeded", http.StatusTooManyRequests); return }
		intent, duplicate, err := withdrawal.CreateIntent(*data, request)
		if err != nil { http.Error(w, err.Error(), http.StatusBadRequest); return }
		status := http.StatusAccepted
		if duplicate { status = http.StatusOK }
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"intent": intent, "duplicate": duplicate, "funds_moved": false})
	})
	mux.HandleFunc("/api/v1/gross-chain/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		_ = json.NewEncoder(w).Encode(journal.Status())
	})
	mux.HandleFunc("/api/v1/gross-chain/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		events, err := journal.Events()
		if err != nil {
			http.Error(w, "journal unavailable", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"events": events, "count": len(events), "execution_enabled": false})
	})
	// Bitcoin Mainnet gateway: only broadcasts transactions already signed by
	// an external Bitcoin wallet. It never handles private keys or debits this chain.
	mux.HandleFunc("/api/v1/bitcoin/mainnet/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		endpoint := os.Getenv("BITCOIN_RPC_URL")
		if endpoint == "" {
			endpoint = os.Getenv("QUICKNODE_BITCOIN_RPC_URL")
		}
		rpcToken := os.Getenv("BITCOIN_RPC_TOKEN")
		if rpcToken == "" {
			rpcToken = os.Getenv("QUICKNODE_BITCOIN_RPC_TOKEN")
		}
		if endpoint == "" {
			_ = json.NewEncoder(w).Encode(map[string]any{"configured": false, "chain": "unknown", "broadcast_enabled": false, "reason": "BITCOIN_RPC_URL is not configured"})
			return
		}
		client, err := bitcoinrpc.NewWithToken(endpoint, rpcToken)
		if err != nil {
			http.Error(w, "Bitcoin RPC configuration is invalid", http.StatusServiceUnavailable)
			return
		}
		info, err := client.BlockchainInfo(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"configured": true, "chain": info.Chain, "blocks": info.Blocks, "headers": info.Headers, "initial_block_download": info.InitialBlockDownload, "broadcast_enabled": bitcoinMainnetBroadcastEnabled() && info.Chain == "main" && !info.InitialBlockDownload})
	})
	// Bitcoin Core PSBT signer API. The authenticated exchange withdrawal worker
	// calls this V31 endpoint; V31 delegates PSBT creation/signing to its configured
	// Bitcoin Core Mainnet reserve wallet and never broadcasts from this handler.
	// Read-only signer readiness. The authenticated caller receives booleans
	// only; the seed and private key are never returned or logged.
	mux.HandleFunc("/api/v1/native-reserve/signer/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		expectedToken := strings.TrimSpace(os.Getenv("V31_NATIVE_RESERVE_SIGNER_TOKEN"))
		providedToken := strings.TrimSpace(r.Header.Get("X-V31-Reserve-Signer-Token"))
		if len(expectedToken) < 32 || len(providedToken) != len(expectedToken) ||
			subtle.ConstantTimeCompare([]byte(providedToken), []byte(expectedToken)) != 1 {
			http.Error(w, "unauthorized native reserve signer status request", http.StatusUnauthorized)
			return
		}
		reserveAddress := strings.TrimSpace(os.Getenv("V31_NATIVE_RESERVE_ADDRESS"))
		seed := strings.TrimSpace(os.Getenv("V31_NATIVE_RESERVE_SIGNING_SEED_HEX"))
		keyMatches := withdrawal.NativeReserveSigningKeyMatches(seed, reserveAddress)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"configured": seed != "",
			"reserve_address_configured": reserveAddress != "",
			"key_matches_reserve": keyMatches,
			"ready": keyMatches,
		})
	})
	// V31-native reserve withdrawal signing. This endpoint signs canonical
	// native-chain transactions only; it never calls Bitcoin Core or broadcasts.
	mux.HandleFunc("/api/v1/native-reserve/withdrawals/sign", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		expectedToken := strings.TrimSpace(os.Getenv("V31_NATIVE_RESERVE_SIGNER_TOKEN"))
		providedToken := strings.TrimSpace(r.Header.Get("X-V31-Reserve-Signer-Token"))
		if len(expectedToken) < 32 || len(providedToken) != len(expectedToken) ||
			subtle.ConstantTimeCompare([]byte(providedToken), []byte(expectedToken)) != 1 {
			http.Error(w, "unauthorized native reserve signer request", http.StatusUnauthorized)
			return
		}
		if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
			http.Error(w, "application/json required", http.StatusUnsupportedMediaType)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		var request withdrawal.NativeReserveSignRequest
		if err := dec.Decode(&request); err != nil {
			http.Error(w, "invalid V31 native reserve withdrawal request", http.StatusBadRequest)
			return
		}
		if len(request.Inputs) == 0 || len(request.Inputs) > 100 {
			http.Error(w, "1..100 reserved native UTXOs are required", http.StatusBadRequest)
			return
		}
		// Refuse to sign an outpoint already held by a local pending transaction.
		mempoolMu.Lock()
		conflict := false
		for _, pending := range mempool {
			for _, pendingInput := range pending.Inputs {
				for _, selected := range request.Inputs {
					if pendingInput.Previous.TxID == selected.TxID && pendingInput.Previous.Index == selected.Index {
						conflict = true
					}
				}
			}
		}
		mempoolMu.Unlock()
		if conflict {
			http.Error(w, "one or more reserve inputs are already used by a pending V31 transaction", http.StatusConflict)
			return
		}
		// The signer independently enforces the pinned V31 Mainnet identity.
		// It must not rely only on the worker's preflight checks.
		status := node.Status()
		expectedGenesisHash := core.NewGenesis(c.Difficulty).Blocks[0].Hash
		if !nativeReserveSignerEnabled(status, expectedGenesisHash) {
			http.Error(w, "V31 Mainnet Genesis and synchronized peer are not verified", http.StatusServiceUnavailable)
			return
		}
		node.Mu.Lock()
		result, err := withdrawal.SignNativeReserveWithdrawal(
			c,
			os.Getenv("V31_NATIVE_RESERVE_ADDRESS"),
			os.Getenv("V31_NATIVE_RESERVE_SIGNING_SEED_HEX"),
			request,
		)
		node.Mu.Unlock()
		if err != nil {
			log.Printf("V31 native reserve withdrawal signing rejected: %v", err)
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		_ = json.NewEncoder(w).Encode(result)
	})
	mux.HandleFunc("/api/v1/bitcoin/mainnet/withdrawals/sign", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		expectedToken := strings.TrimSpace(os.Getenv("BITCOIN_MAINNET_SIGNER_API_TOKEN"))
		providedToken := strings.TrimSpace(r.Header.Get("X-Bitcoin-Signer-Token"))
		if len(expectedToken) < 32 || len(providedToken) != len(expectedToken) ||
			subtle.ConstantTimeCompare([]byte(providedToken), []byte(expectedToken)) != 1 {
			http.Error(w, "unauthorized signer request", http.StatusUnauthorized)
			return
		}
		if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
			http.Error(w, "application/json required", http.StatusUnsupportedMediaType)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		var request bitcoinrpc.MainnetSignRequest
		if err := dec.Decode(&request); err != nil {
			http.Error(w, "invalid Bitcoin Mainnet PSBT signing request", http.StatusBadRequest)
			return
		}
		if request.Network != "bitcoin-mainnet" {
			http.Error(w, "Bitcoin Mainnet is the only supported signing network", http.StatusBadRequest)
			return
		}
		configuredChange := strings.TrimSpace(os.Getenv("BITCOIN_CORE_CHANGE_ADDRESS"))
		if configuredChange == "" || (request.ChangeAddress != "" && request.ChangeAddress != configuredChange) {
			http.Error(w, "Bitcoin Core reserve change address is not configured or does not match", http.StatusServiceUnavailable)
			return
		}
		request.ChangeAddress = configuredChange
		coreWallet, err := bitcoinrpc.NewCoreWallet(bitcoinrpc.CoreWalletConfig{
			URL: os.Getenv("BITCOIN_CORE_RPC_URL"),
			Username: os.Getenv("BITCOIN_CORE_RPC_USERNAME"),
			Password: os.Getenv("BITCOIN_CORE_RPC_PASSWORD"),
			Wallet: os.Getenv("BITCOIN_CORE_WALLET_NAME"),
		})
		if err != nil {
			http.Error(w, "Bitcoin Core signer is not configured", http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		result, err := coreWallet.SignMainnetPSBT(ctx, request)
		if err != nil {
			log.Printf("Bitcoin Mainnet PSBT signing rejected: %v", err)
			http.Error(w, "Bitcoin Mainnet PSBT signing failed: "+err.Error(), http.StatusUnprocessableEntity)
			return
		}
		_ = json.NewEncoder(w).Encode(result)
	})
	mux.HandleFunc("/api/v1/bitcoin/mainnet/broadcast", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		if !bitcoinMainnetBroadcastEnabled() {
			http.Error(w, "Bitcoin Mainnet broadcast is disabled; enable it only after release verification", http.StatusServiceUnavailable)
			return
		}
		endpoint := os.Getenv("BITCOIN_RPC_URL")
		if endpoint == "" {
			endpoint = os.Getenv("QUICKNODE_BITCOIN_RPC_URL")
		}
		rpcToken := os.Getenv("BITCOIN_RPC_TOKEN")
		if rpcToken == "" {
			rpcToken = os.Getenv("QUICKNODE_BITCOIN_RPC_TOKEN")
		}
		if endpoint == "" {
			http.Error(w, "QuickNode Bitcoin Mainnet RPC is not configured", http.StatusServiceUnavailable)
			return
		}
		client, err := bitcoinrpc.NewWithToken(endpoint, rpcToken)
		if err != nil {
			http.Error(w, "Bitcoin RPC configuration is invalid", http.StatusServiceUnavailable)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		var body struct {
			RawTxHex string `json:"raw_tx_hex"`
		}
		if err := dec.Decode(&body); err != nil {
			http.Error(w, "invalid JSON body", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(body.RawTxHex) == "" {
			http.Error(w, "raw_tx_hex is required", http.StatusBadRequest)
			return
		}
		txid, info, err := client.BroadcastMainnet(r.Context(), body.RawTxHex)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "broadcast_to_bitcoin_mainnet", "network": "bitcoin-mainnet", "txid": txid, "blocks": info.Blocks, "note": "This is a Bitcoin Mainnet transaction, separate from the native asset on this chain."})
	})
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
		reserves, err := c.AMMReservesChecked()
		if err != nil {
			http.Error(w, "canonical AMM reserve state failed validation", http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"network_id": core.NetworkID, "height": len(c.Blocks) - 1,
			"tip_hash": c.Blocks[len(c.Blocks)-1].Hash,
			"reserves": reserves,
			"state_source": "canonical_tagged_utxo_scan",
			"lp_shares_enabled": true,
			"swap_validation_supported": true,
			"swaps_enabled": false,
			"execution_available": false,
			"execution_reason": "Consensus validates pool_swap and LP transitions, but production execution remains disabled until a secure reserve-owner signing path is deployed.",
			"warning": "Consensus LP and swap validation support does not imply that a pool is funded or that a production reserve signer is available.",
		})
	})
	mux.HandleFunc("/api/v1/amm/state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		canonicalPools := make([]core.AMMPoolRegistration, 0, len(c.AMMPools))
		for _, pool := range c.AMMPools {
			canonicalPools = append(canonicalPools, pool)
		}
		sort.Slice(canonicalPools, func(i, j int) bool { return canonicalPools[i].ID < canonicalPools[j].ID })
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"network_id": core.NetworkID,
			"height": len(c.Blocks) - 1,
			"tip_hash": c.Blocks[len(c.Blocks)-1].Hash,
			"pools": canonicalPools,
			"development_snapshot_pools": ammEngine.Pools(),
			"state_source": "canonical_block_replay",
			"consensus_integrated": true,
			"lp_shares_enabled": true,
			"swap_validation_supported": true,
			"swaps_enabled": false,
			"execution_available": false,
			"execution_reason": "Production swap execution requires a secure reserve-owner signing path; no automated reserve signer is deployed.",
			"warning": "Canonical pool registrations and reserve transitions are consensus-derived. Development snapshot pools are reported separately and are not canonical liquidity.",
		})
	})
	// Same-origin swap website. A quote is never fabricated: executable routes
	// require a consensus-verified external asset and real funded market.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		page, err := webFiles.ReadFile("web/index.html")
		if err != nil {
			http.Error(w, "official portal unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	})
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
		// Build a wallet view that accounts for mempool reservations immediately.
		// Confirmed balance remains separate from the projected balance so the UI
		// never presents an unconfirmed transfer as a mined confirmation.
		node.Mu.Lock()
		confirmed := c.Balance(a)
		height := len(c.Blocks) - 1
		tipHash := c.Blocks[height].Hash
		nextHeight := uint64(len(c.Blocks))
		utxos := c.FindAssetUTXOs(a, core.AssetID)
		mempoolMu.Lock()
		reserved := make(map[string]bool)
		var pendingSpent, pendingReceived int64
		for _, pending := range mempool {
			for _, in := range pending.Inputs {
				key := core.Key(in.Previous)
				if u, ok := c.UTXOs[key]; ok && u.Output.Address == a && u.Output.OutputAssetID() == core.AssetID {
					reserved[key] = true
					if pendingSpent <= int64(^uint64(0)>>1)-u.Output.Value {
						pendingSpent += u.Output.Value
					}
				}
			}
			for _, out := range pending.Outputs {
				if out.Address == a && out.OutputAssetID() == core.AssetID && pendingReceived <= int64(^uint64(0)>>1)-out.Value {
					pendingReceived += out.Value
				}
			}
		}
		mempoolMu.Unlock()
		node.Mu.Unlock()
		available, spendable := walletSpendableUTXOs(utxos, reserved, nextHeight)
		projected := confirmed - pendingSpent
		if pendingReceived > 0 && projected <= int64(^uint64(0)>>1)-pendingReceived {
			projected += pendingReceived
		}
		json.NewEncoder(w).Encode(map[string]any{
			"network_id": core.NetworkID, "address": a,
			"balance_satoshi": confirmed, "confirmed_balance_satoshi": confirmed,
			"projected_balance_satoshi": projected,
			"spendable_balance_satoshi": spendable,
			"pending_spent_satoshi": pendingSpent, "pending_received_satoshi": pendingReceived,
			"pending_reserved_utxos": len(reserved), "coinbase_maturity": core.CoinbaseMaturity,
			// Preserve the established full-UTXO API contract for reserve scanners.
			// Wallet transaction construction must use spendable_utxos instead.
			"utxos": utxos, "spendable_utxos": available, "height": height,
			"block_hash": tipHash,
			"status": "confirmed_plus_local_mempool_reservations",
		})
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
			"execution_reason":    "Read-only quote only. Current pool_swap consensus requires the reserve-owner signature for every reserve UTXO; no safe automated reserve signer or permissionless pool script is deployed.",
		})
	})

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
		node.Mu.Lock()
		height := len(c.Blocks) - 1
		tipHash := c.Blocks[height].Hash
		genesisHash := c.Blocks[0].Hash
		reserves := c.LiquidityReserves()
		node.Mu.Unlock()
		var total int64
		for _, amount := range reserves {
			total += amount
		}
		json.NewEncoder(w).Encode(map[string]any{
			"chain_id": core.NetworkID, "asset_id": core.AssetID,
			"genesis_hash": genesisHash, "asset": core.Symbol, "unit": "satoshi",
			"height": height, "tip_hash": tipHash, "total_native_reserve": total, "pools": reserves,
		})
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
		status := node.Status()
		expectedGenesisHash := core.NewGenesis(c.Difficulty).Blocks[0].Hash
		networkStatus := networkStatusForNode(core.NetworkID, status, expectedGenesisHash)
		json.NewEncoder(w).Encode(map[string]any{
			"chain_id": core.NetworkID, "asset_id": core.AssetID, "symbol": core.Symbol,
			"address_prefix": core.AddressPrefix, "decimals": 8, "max_supply_base_units": core.MaxSupply,
			"halving_interval_blocks": core.HalvingInterval, "proof_of_work": "double_sha256",
			"genesis_hash": status.GenesisHash, "network_status": networkStatus,
			"active_peer_count": status.ActivePeerCount, "synchronized_peer_count": status.SynchronizedPeerCount,
		})
	})
	mux.HandleFunc("/api/v1/node/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet { http.Error(w, "GET required", http.StatusMethodNotAllowed); return }
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(node.Status())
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
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var tx core.Transaction
		if decoder.Decode(&tx) != nil {
			http.Error(w, "invalid JSON transaction", http.StatusBadRequest)
			return
		}
		if !allowWalletSend(r.RemoteAddr, tx) {
			http.Error(w, "wallet transaction rate limit exceeded", http.StatusTooManyRequests)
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
		status := "accepted_locally_no_known_peers"
		if relay.Attempted > 0 && relay.Accepted == relay.Attempted {
			status = "accepted_and_acknowledged_by_all_known_peers"
		} else if relay.Attempted > 0 {
			status = "accepted_locally_peer_relay_incomplete"
		}
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": status,
			"txid": tx.ID,
			"peers_attempted": relay.Attempted,
			"peers_accepted": relay.Accepted,
			"peer_errors": relay.Errors,
		})
	})

	// Authenticated AMM submit path: user inputs are signed by the wallet;
	// only canonical reserve inputs are delegated to the isolated signer.
	mux.HandleFunc("/api/v1/amm/swap/submit", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		expectedRPCToken := strings.TrimSpace(os.Getenv("RPC_AUTH_TOKEN"))
		if len(expectedRPCToken) < 32 || len(r.Header.Get("x-token")) != len(expectedRPCToken) ||
			subtle.ConstantTimeCompare([]byte(r.Header.Get("x-token")), []byte(expectedRPCToken)) != 1 {
			http.Error(w, "unauthorized AMM submit request", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var request struct {
			PoolID string `json:"pool_id"`
			Transaction core.Transaction `json:"transaction"`
		}
		if err := decoder.Decode(&request); err != nil {
			http.Error(w, "invalid AMM swap request", http.StatusBadRequest)
			return
		}
		tx := request.Transaction
		if request.PoolID == "" || tx.AMMAction != "pool_swap" || tx.AMMPoolID != request.PoolID ||
			len(tx.Inputs) == 0 || len(tx.Outputs) == 0 {
			http.Error(w, "only a complete pool_swap transaction for the requested pool is accepted", http.StatusBadRequest)
			return
		}
		if !allowWalletSend(r.RemoteAddr, tx) {
			http.Error(w, "AMM submit rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		endpoint := strings.TrimSpace(os.Getenv("AMM_SIGNER_URL"))
		token := strings.TrimSpace(os.Getenv("AMM_SIGNER_TOKEN"))
		owner := strings.TrimSpace(os.Getenv("AMM_RESERVE_OWNER_ADDRESS"))
		if endpoint == "" || token == "" || owner == "" {
			http.Error(w, "AMM reserve signer is not configured; swap execution remains disabled", http.StatusServiceUnavailable)
			return
		}
		// Snapshot canonical UTXOs. acceptPending revalidates against the live
		// chain again after signing, preventing a stale snapshot from being spent.
		node.Mu.Lock()
		utxos := make(map[string]core.UTXO, len(c.UTXOs))
		for key, value := range c.UTXOs {
			utxos[key] = value
		}
		node.Mu.Unlock()
		signer := &amm.RemoteReserveSigner{
			Endpoint: endpoint, BearerToken: token, OwnerAddress: owner,
			Timeout: 10 * time.Second,
		}
		signed, err := signer.SignReserveInputs(r.Context(), request.PoolID, tx, utxos)
		if err != nil {
			log.Printf("AMM reserve signing rejected pool=%s: %v", request.PoolID, err)
			http.Error(w, "AMM reserve signing failed; transaction was not submitted", http.StatusServiceUnavailable)
			return
		}
		if err := acceptPending(signed); err != nil {
			if errors.Is(err, errInputReserved) {
				http.Error(w, "AMM input already reserved by a pending transaction", http.StatusConflict)
			} else {
				http.Error(w, "signed AMM transaction failed live consensus validation", http.StatusBadRequest)
			}
			return
		}
		relay := node.BroadcastTransaction(signed)
		status := "accepted_locally_no_known_peers"
		if relay.Attempted > 0 && relay.Accepted == relay.Attempted {
			status = "accepted_and_acknowledged_by_all_known_peers"
		} else if relay.Attempted > 0 {
			status = "accepted_locally_peer_relay_incomplete"
		}
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": status, "txid": signed.ID, "pool_id": request.PoolID,
			"reserve_signatures_verified": true,
			"peers_attempted": relay.Attempted, "peers_accepted": relay.Accepted,
			"peer_errors": relay.Errors,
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
	// Automatic mining runs in the background after one explicit wallet action.
	// Only the public payout address is sent; wallet private keys stay in-browser.
	var miningMu sync.Mutex
	var miningCancel context.CancelFunc
	var miningRunning bool
	var miningAddress string
	var miningBlocks uint64
	var miningLastError string

	genesisReserveReady := func() bool {
		if len(c.Blocks) == 0 {
			return false
		}
		for _, tx := range c.Blocks[0].Transactions {
			for _, out := range tx.Outputs {
				if out.Value == core.GenesisReserve && out.OutputAssetID() == core.AssetID &&
					out.PoolID == "" && out.LPTokenPoolID == "" &&
					out.Address == core.GenesisReserveAddress {
					return true
				}
			}
		}
		return false
	}

	miningStatus := func() map[string]any {
		miningMu.Lock()
		defer miningMu.Unlock()
		node.Mu.Lock()
		height := len(c.Blocks) - 1
		tipHash := ""
		if len(c.Blocks) > 0 { tipHash = c.Blocks[len(c.Blocks)-1].Hash }
		nextReward := core.Reward(uint64(len(c.Blocks)))
		node.Mu.Unlock()
		return map[string]any{
			"network_id": core.NetworkID, "running": miningRunning,
			"address": miningAddress, "blocks_mined_this_session": miningBlocks,
			"last_error": miningLastError, "height": height, "tip_hash": tipHash,
			"next_reward_base_units": nextReward,
			"genesis_reserve_ready":  genesisReserveReady(),
		}
	}

	runMiner := func(ctx context.Context, address string) {
		defer func() {
			miningMu.Lock()
			miningRunning = false
			miningCancel = nil
			miningMu.Unlock()
		}()
		// A one-second pacing interval protects the shared Railway CPU while
		// keeping block production automatic and independent of browser requests.
		pacer := time.NewTicker(time.Second)
		defer pacer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			mempoolMu.Lock()
			txs := make([]core.Transaction, 0, len(mempool))
			for _, tx := range mempool {
				txs = append(txs, tx)
			}
			mempoolMu.Unlock()
			// Serialize block creation with peer chain replacement.
			node.Mu.Lock()
			b, err := c.Mine(address, txs)
			node.Mu.Unlock()
			if err != nil {
				miningMu.Lock()
				miningLastError = err.Error()
				miningMu.Unlock()
				return
			}
			mempoolMu.Lock()
			for _, tx := range b.Transactions[1:] {
				delete(mempool, tx.ID)
			}
			if err := persistMempoolLocked(mempoolPath, mempool); err != nil {
				log.Printf("persist mempool after mining: %v", err)
			}
			mempoolMu.Unlock()
			save()
			node.Broadcast()
			miningMu.Lock()
			miningBlocks++
			miningLastError = ""
			miningMu.Unlock()
			log.Printf("automatic mining: height=%d hash=%s payout=%s", b.Height, b.Hash, address)
			select {
			case <-ctx.Done():
				return
			case <-pacer.C:
			}
		}
	}

	mux.HandleFunc("/api/v1/mining/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		_ = json.NewEncoder(w).Encode(miningStatus())
	})
	mux.HandleFunc("/api/v1/mining/start", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		// Do not mine until the 5M BTC reserve is part of canonical Genesis.
		if !genesisReserveReady() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "mining is locked until the 5,000,000 BTC Genesis reserve is committed to consensus and verified"})
			return
		}
		var req struct {
			Address string `json:"address"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if !strings.HasPrefix(req.Address, core.AddressPrefix) || len(req.Address) != len(core.AddressPrefix)+64 {
			http.Error(w, "invalid miner address", http.StatusBadRequest)
			return
		}
		miningMu.Lock()
		if miningRunning {
			miningMu.Unlock()
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "mining is already running"})
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		miningCancel, miningRunning, miningAddress, miningBlocks, miningLastError = cancel, true, req.Address, 0, ""
		miningMu.Unlock()
		go runMiner(ctx, req.Address)
		_ = json.NewEncoder(w).Encode(miningStatus())
	})
	mux.HandleFunc("/api/v1/mining/stop", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		miningMu.Lock()
		cancel := miningCancel
		miningMu.Unlock()
		if cancel != nil {
			cancel()
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"stopping": cancel != nil})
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
	rpcToken := os.Getenv("RPC_AUTH_TOKEN")
	if rpcToken == "" && !strings.HasPrefix(*rpc, "127.0.0.1:") && !strings.HasPrefix(*rpc, "localhost:") {
		log.Fatal("RPC_AUTH_TOKEN required for non-loopback RPC")
	}
	var rpcHandler http.Handler = mux
	if rpcToken != "" {
		rpcHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			publicWalletRead := r.Method == http.MethodGet && (
				r.URL.Path == "/" ||
				r.URL.Path == "/wallet" ||
				r.URL.Path == "/swap" ||
				r.URL.Path == "/health" ||
				r.URL.Path == "/api/v1/network/identity" ||
				r.URL.Path == "/api/v1/node/mempool" ||
				r.URL.Path == "/api/v1/liquidity/reserves" ||
				r.URL.Path == "/api/v1/tx" ||
				r.URL.Path == "/api/v1/wallet/balance" ||
				r.URL.Path == "/api/v1/wallet/history" ||
				r.URL.Path == "/api/v1/wallet/assets" ||
				r.URL.Path == "/api/v1/mining/status")
			publicSignedWalletSend := r.Method == http.MethodPost && r.URL.Path == "/tx"
			publicWithdrawalRead := r.Method == http.MethodGet && r.URL.Path == "/api/v1/withdrawal/networks"
			publicWithdrawalIntent := (r.Method == http.MethodPost || r.Method == http.MethodGet) && r.URL.Path == "/api/v1/withdrawal/intents"
			if publicWalletRead || publicSignedWalletSend || publicWithdrawalRead || publicWithdrawalIntent ||
				(r.URL.Path == "/health" && r.Method == http.MethodGet) ||
				(r.URL.Path == "/api/v1/bitcoin/mainnet/status" && r.Method == http.MethodGet) {
				mux.ServeHTTP(w, r)
				return
			}
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("x-token")), []byte(rpcToken)) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			mux.ServeHTTP(w, r)
		})
	}
	log.Printf("P2P %s; RPC %s; authenticated=%t", *listen, *rpc, rpcToken != "")
	log.Fatal(http.ListenAndServe(*rpc, rpcHandler))
}
