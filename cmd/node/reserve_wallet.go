package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"bitcoin-core-v3/internal/core"
	"bitcoin-core-v3/internal/p2p"
	"bitcoin-core-v3/internal/wallet"
)

// registerNativeReserveWalletRoutes exposes only the native BTC reserve
// signing operation. The encrypted browser backup is stored on the node's
// persistent volume; plaintext key material is decrypted only per request.
func registerNativeReserveWalletRoutes(mux *http.ServeMux, dataDir string, node *p2p.Node, chain *core.Chain) {
	backupPath := filepath.Join(dataDir, "reserve-wallet-backup.json")
	var backupMu sync.Mutex

	mux.HandleFunc("/api/v1/reserve-wallet/import", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		var req struct {
			Backup   json.RawMessage `json:"backup"`
			Password string          `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid backup request", http.StatusBadRequest)
			return
		}
		address, err := wallet.BrowserBackupAddress(req.Backup, req.Password)
		if err != nil {
			http.Error(w, "wallet backup could not be unlocked", http.StatusBadRequest)
			return
		}
		if address != core.GenesisReserveAddress {
			http.Error(w, "backup address does not match the configured Genesis reserve address", http.StatusConflict)
			return
		}
		backupMu.Lock()
		defer backupMu.Unlock()
		tmp := backupPath + ".tmp"
		if err := os.WriteFile(tmp, req.Backup, 0600); err != nil {
			http.Error(w, "could not persist encrypted wallet backup", http.StatusInternalServerError)
			return
		}
		if err := os.Rename(tmp, backupPath); err != nil {
			_ = os.Remove(tmp)
			http.Error(w, "could not commit encrypted wallet backup", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "encrypted_reserve_backup_imported",
			"address": address,
			"private_key_persisted": false,
		})
	})

	mux.HandleFunc("/api/v1/reserve-wallet/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		backupMu.Lock()
		_, err := os.Stat(backupPath)
		backupMu.Unlock()
		node.Mu.Lock()
		balance := chain.Balance(core.GenesisReserveAddress)
		spendable := chain.SpendableBalance(core.GenesisReserveAddress)
		utxos := chain.FindAssetUTXOs(core.GenesisReserveAddress, core.AssetID)
		height := len(chain.Blocks) - 1
		node.Mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"network_id": core.NetworkID,
			"address": core.GenesisReserveAddress,
			"backup_imported": err == nil,
			"balance_base_units": balance,
			"spendable_base_units": spendable,
			"utxo_count": len(utxos),
			"height": height,
			"signing_enabled": err == nil,
		})
	})

	mux.HandleFunc("/api/v1/reserve-wallet/sign", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		var req struct {
			To      string         `json:"to"`
			Amount  int64          `json:"amount_base_units"`
			Fee     int64          `json:"fee_base_units"`
			Inputs  []core.Outpoint `json:"selected_outpoints"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid signing request", http.StatusBadRequest)
			return
		}
		if !validNativeReserveAddress(req.To) || req.Amount <= 0 || req.Fee < 0 ||
			req.Amount > core.MaxSupply || req.Fee > core.MaxSupply-req.Amount ||
			len(req.Inputs) == 0 || len(req.Inputs) > 1000 {
			http.Error(w, "invalid destination, amount, fee, or selected inputs", http.StatusBadRequest)
			return
		}
		password := r.Header.Get("x-reserve-wallet-password")
		if password == "" {
			http.Error(w, "reserve wallet password header is required", http.StatusUnauthorized)
			return
		}
		backupMu.Lock()
		backup, err := os.ReadFile(backupPath)
		backupMu.Unlock()
		if err != nil {
			http.Error(w, "encrypted reserve wallet backup is not imported", http.StatusServiceUnavailable)
			return
		}
		reserveWallet, err := wallet.LoadBrowserBackup(backup, password)
		if err != nil || reserveWallet.Address != core.GenesisReserveAddress {
			http.Error(w, "reserve wallet could not be unlocked", http.StatusUnauthorized)
			return
		}
		defer func() { reserveWallet.PrivateKey = "" }()

		selected := make(map[string]bool, len(req.Inputs))
		for _, outpoint := range req.Inputs {
			key := core.Key(outpoint)
			if selected[key] {
				http.Error(w, "duplicate selected outpoint", http.StatusBadRequest)
				return
			}
			selected[key] = true
		}
		node.Mu.Lock()
		available := chain.FindAssetUTXOs(core.GenesisReserveAddress, core.AssetID)
		nextHeight := uint64(len(chain.Blocks))
		chosen := make([]core.UTXO, 0, len(req.Inputs))
		for _, u := range available {
			key := core.Key(u.Outpoint)
			if !selected[key] {
				continue
			}
			if u.Output.PoolID != "" || u.Output.AMMReservePoolID != "" || u.Output.LPTokenPoolID != "" {
				continue
			}
			if u.Coinbase && (nextHeight < u.Height || nextHeight-u.Height < core.CoinbaseMaturity) {
				continue
			}
			chosen = append(chosen, u)
			delete(selected, key)
		}
		node.Mu.Unlock()
		if len(selected) != 0 || len(chosen) != len(req.Inputs) {
			http.Error(w, "one or more selected reserve UTXOs are unavailable or immature", http.StatusConflict)
			return
		}
		tx, err := reserveWallet.CreateTransaction(chosen, req.To, req.Amount, req.Fee)
		if err != nil {
			http.Error(w, "reserve transaction could not be signed", http.StatusBadRequest)
			return
		}
		if len(tx.Inputs) != len(chosen) {
			http.Error(w, "selected inputs exceed the exact amount and fee; retry with a minimal input set", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "signed_native_transaction",
			"network_id": core.NetworkID,
			"reserve_address": reserveWallet.Address,
			"txid": tx.ID,
			"transaction": tx,
			"broadcasted": false,
		})
	})
}

func validNativeReserveAddress(address string) bool {
	if len(address) != len(core.AddressPrefix)+64 || !strings.HasPrefix(address, core.AddressPrefix) {
		return false
	}
	for _, r := range address[len(core.AddressPrefix):] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}

