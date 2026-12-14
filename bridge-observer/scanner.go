package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)


type depositScriptsResponse struct {
 Network string `json:"network"`
 Scripts []string `json:"scripts"`
}
func refreshCustomerDepositScripts(ctx context.Context, cfg config) error {
 endpoint := strings.TrimSpace(os.Getenv("BTC_DEPOSIT_SCRIPTS_URL"))
 if endpoint == "" { return errors.New("BTC_DEPOSIT_SCRIPTS_URL is not configured") }
 req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
 if err != nil { return err }
 req.Header.Set("Authorization", "Bearer "+cfg.apiToken)
 req.Header.Set("Accept", "application/json")
 resp, err := (&http.Client{Timeout:12*time.Second}).Do(req)
 if err != nil { return err }
 defer resp.Body.Close()
 if resp.StatusCode != http.StatusOK { return fmt.Errorf("deposit script registry returned HTTP %d", resp.StatusCode) }
 var payload depositScriptsResponse
 if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil { return fmt.Errorf("decode deposit script registry: %w", err) }
 if payload.Network != "bitcoin-mainnet" || len(payload.Scripts)>10000 { return errors.New("deposit script registry network or size is invalid") }
 next := make(map[string]bool,len(payload.Scripts))
 for _, raw := range payload.Scripts {
  script := strings.ToLower(strings.TrimSpace(raw))
  if script=="" || len(script)%2!=0 { return errors.New("deposit script registry contains invalid script hex") }
  if _,err:=hex.DecodeString(script); err!=nil { return errors.New("deposit script registry contains invalid script hex") }
  next[script]=true
 }
 cfg.scriptsMu.Lock(); cfg.dynamicScripts=next; cfg.scriptsMu.Unlock()
 log.Printf("Bitcoin Mainnet customer deposit script registry refreshed: %d active scripts",len(next))
 return nil
}
func startCustomerDepositScriptRefresh(ctx context.Context,cfg config) {
 refresh:=func() {
  callCtx,cancel:=context.WithTimeout(ctx,15*time.Second); defer cancel()
  if err:=refreshCustomerDepositScripts(callCtx,cfg); err!=nil { log.Printf("customer deposit script refresh deferred: %v",err) }
 }
 refresh()
 go func() {
  ticker:=time.NewTicker(60*time.Second); defer ticker.Stop()
  for { select { case <-ctx.Done(): return; case <-ticker.C: refresh() } }
 }()
}

type scanCursor struct {
	Height int64 `json:"height"`
	Hash string `json:"hash"`
	StartHeight int64 `json:"start_height"`
}

type scannedBlock struct {
	Hash string `json:"hash"`
	Tx []struct {
		TxID string `json:"txid"`
		Vout []struct {
			N uint32 `json:"n"`
			Value json.Number `json:"value"`
			ScriptPubKey struct { Hex string `json:"hex"` } `json:"scriptPubKey"`
		} `json:"vout"`
	} `json:"tx"`
}

func readScanCursor(path string, start int64, rpc rpcClient) (scanCursor, error) {
	var raw []byte
	var err error
	if observerObjectStore != nil {
		var found bool
		raw, found, err = observerObjectStore.get("scan-cursor.json")
		if err == nil && !found { err = os.ErrNotExist }
	} else {
		raw, err = os.ReadFile(path)
	}
	if err == nil {
		var c scanCursor
		if err = json.Unmarshal(raw, &c); err != nil { return c, errors.New("scan cursor is corrupt; refusing to guess scan position") }
		if start < 0 { start = c.StartHeight }
		if c.StartHeight != start || c.Height < start-1 { return c, errors.New("BTC_SCAN_START_HEIGHT changed; refusing unsafe cursor reset") }
		return c, nil
	}
	if !os.IsNotExist(err) { return scanCursor{}, err }
	if start < 0 {
		var info struct {
			Chain string `json:"chain"`
			Blocks int64 `json:"blocks"`
			InitialBlockDownload bool `json:"initialblockdownload"`
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := rpc.call(ctx, "getblockchaininfo", []any{}, &info); err != nil { return scanCursor{}, err }
		if info.Chain != "main" || info.InitialBlockDownload { return scanCursor{}, errors.New("cannot establish a new-deposit start point: Bitcoin Core is not synced to Mainnet") }
		start = info.Blocks + 1
		log.Printf("new-deposit monitoring starts after current Bitcoin Mainnet tip at height %d; historical outputs are not credited", start-1)
	}
	c := scanCursor{Height:start-1, StartHeight:start}
	if c.Height >= 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := rpc.call(ctx, "getblockhash", []any{c.Height}, &c.Hash); err != nil { return c, err }
	}
	return c, writeScanCursor(path, c)
}

func writeScanCursor(path string, c scanCursor) error {
	b, err := json.Marshal(c)
	if err != nil { return err }
	b = append(b, '\n')
	if observerObjectStore != nil {
		return observerObjectStore.put("scan-cursor.json", b)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil { return err }
	tmp := path + ".tmp"
	if err = os.WriteFile(tmp, b, 0600); err != nil { return err }
	return os.Rename(tmp, path)
}

func verifyBitcoinTxProof(ctx context.Context, rpc rpcClient, txid, blockHash string) error {
	var proof string
	if err := rpc.call(ctx, "gettxoutproof", []any{[]string{txid}, blockHash}, &proof); err != nil { return err }
	var ids []string
	if err := rpc.call(ctx, "verifytxoutproof", []any{proof}, &ids); err != nil { return err }
	for _, id := range ids { if strings.EqualFold(id, txid) { return nil } }
	return errors.New("Bitcoin Core proof does not contain transaction")
}

func scanOneBlock(ctx context.Context, cfg config, journal *eventJournal, height int64, hash string) error {
	var block scannedBlock
	if err := cfg.rpc.call(ctx, "getblock", []any{hash, 2}, &block); err != nil { return err }
	if block.Hash != hash { return errors.New("Bitcoin Core returned a different block hash") }
	var header struct { Confirmations int64 `json:"confirmations"`; Height int64 `json:"height"`; Hash string `json:"hash"` }
	if err := cfg.rpc.call(ctx, "getblockheader", []any{hash, true}, &header); err != nil { return err }
	if header.Hash != hash || header.Height != height || header.Confirmations < 1 { return errors.New("block is no longer in the active chain") }
	for _, tx := range block.Tx {
		txid := strings.ToLower(tx.TxID)
		if len(txid) != 64 { continue }
		proofChecked := false
		for _, output := range tx.Vout {
			script := strings.ToLower(output.ScriptPubKey.Hex)
			if !scriptEnabled(cfg, script) { continue }
			if !proofChecked {
				if err := verifyBitcoinTxProof(ctx, cfg.rpc, txid, hash); err != nil { return fmt.Errorf("verify transaction %s: %w", txid, err) }
				proofChecked = true
			}
			sats, err := amountToSats(output.Value); if err != nil { return fmt.Errorf("invalid value in %s:%d: %w", txid, output.N, err) }
			state := "confirming"
			if header.Confirmations >= cfg.minConfirmations { state = "confirmed_observation" }
			ev := bridgeObservation{TxID:txid, Vout:output.N, State:state, BlockHash:hash, BlockHeight:height, Confirmations:header.Confirmations, AmountSatoshis:sats, ScriptPubKey:script, ProofVerified:true}
			if err := journal.record(ev); err != nil { return err }
		}
	}
	return nil
}

func refreshObservedFinality(ctx context.Context, cfg config, journal *eventJournal) {
	for _, ev := range journal.snapshot() {
		if ev.State == "reorged" { continue }
		var h struct { Confirmations int64 `json:"confirmations"`; Height int64 `json:"height"`; Hash string `json:"hash"` }
		if err := cfg.rpc.call(ctx, "getblockheader", []any{ev.BlockHash, true}, &h); err != nil { continue }
		if h.Hash != ev.BlockHash || h.Confirmations < 1 {
			ev.State = "reorged"; ev.Confirmations = 0; ev.BlockHash = ""; ev.ProofVerified = false
			_ = journal.record(ev)
			continue
		}
		ev.Confirmations = h.Confirmations
		ev.BlockHeight = h.Height
		ev.State = "confirming"
		if h.Confirmations >= cfg.minConfirmations { ev.State = "confirmed_observation" }
		_ = journal.record(ev)
	}
}

func nextRPCBackoff(current time.Duration) time.Duration {
	if current <= 0 {
		return 30 * time.Second
	}
	if current >= 15*time.Minute {
		return 15 * time.Minute
	}
	next := current * 2
	if next > 15*time.Minute {
		return 15 * time.Minute
	}
	return next
}

func nextRPCBackoffForError(current time.Duration, err error) time.Duration {
	if err != nil && strings.Contains(err.Error(), "HTTP status 429") {
		// A provider quota response is not a transient node hiccup. Pause
		// long enough to avoid burning the remaining daily request allowance.
		return 6 * time.Hour
	}
	return nextRPCBackoff(current)
}

func runBlockScanner(ctx context.Context, cfg config, journal *eventJournal) {
	startCustomerDepositScriptRefresh(ctx,cfg)
	rawStart := strings.TrimSpace(os.Getenv("BTC_SCAN_START_HEIGHT"))
	var start int64
	var err error
	if strings.EqualFold(rawStart, "tip") {
		start = -1
	} else {
		start, err = strconvParseStartHeight(rawStart)
		if err != nil { log.Printf("Bitcoin block scanner disabled: %v", err); return }
	}
	cursorPath := strings.TrimSpace(os.Getenv("OBSERVER_SCAN_CURSOR"))
	if cursorPath == "" { cursorPath = "/data/scan-cursor.json" }
	var cursor scanCursor
	retryDelay := 30 * time.Second
	for {
		cursor, err = readScanCursor(cursorPath, start, cfg.rpc)
		if err == nil { break }
		if start >= 0 {
			log.Printf("Bitcoin block scanner disabled: %v", err)
			return
		}
		log.Printf("Bitcoin Mainnet tip initialization deferred; retrying in %s: %v", retryDelay, err)
		timer := time.NewTimer(retryDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		retryDelay = nextRPCBackoffForError(retryDelay, err)
	}
	retryDelay = 30 * time.Second
	start = cursor.StartHeight
	log.Printf("Bitcoin Mainnet block scanner monitoring new deposits from height %d", cursor.Height+1)
	for {
		select { case <-ctx.Done(): return; default: }
		cycleCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
		var info struct { Chain string `json:"chain"`; Blocks int64 `json:"blocks"`; InitialBlockDownload bool `json:"initialblockdownload"` }
		err := cfg.rpc.call(cycleCtx, "getblockchaininfo", []any{}, &info)
		if err == nil && (info.Chain != "main" || info.InitialBlockDownload) { err = errors.New("Bitcoin Core is not synced to Mainnet") }
		if err == nil && cursor.Height >= start {
			var active string
			err = cfg.rpc.call(cycleCtx, "getblockhash", []any{cursor.Height}, &active)
			if err == nil && active != cursor.Hash {
				rewind := cursor.Height-12
				if rewind < start-1 { rewind = start-1 }
				cursor.Height = rewind
				cursor.Hash = ""
				if rewind >= 0 { err = cfg.rpc.call(cycleCtx, "getblockhash", []any{rewind}, &cursor.Hash) }
				if err == nil { err = writeScanCursor(cursorPath, cursor) }
				log.Printf("Bitcoin chain reorganization detected; rewound scanner to height %d", rewind)
			}
		}
		if err == nil {
			refreshObservedFinality(cycleCtx, cfg, journal)
			end := info.Blocks
			if end > cursor.Height+500 { end = cursor.Height+500 }
			for h := cursor.Height+1; h <= end; h++ {
				var hash string
				if err = cfg.rpc.call(cycleCtx, "getblockhash", []any{h}, &hash); err != nil { break }
				if err = scanOneBlock(cycleCtx, cfg, journal, h, hash); err != nil { break }
				cursor.Height, cursor.Hash = h, hash
				if err = writeScanCursor(cursorPath, cursor); err != nil { break }
			}
		}
		cancel()
		if err != nil {
			log.Printf("Bitcoin block scan cycle failed (will retry in %s): %v", retryDelay, err)
			retryDelay = nextRPCBackoffForError(retryDelay, err)
		} else {
			retryDelay = 30 * time.Second
		}
		timer := time.NewTimer(retryDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func strconvParseStartHeight(raw string) (int64, error) {
	if strings.TrimSpace(raw) == "" { return 0, errors.New("BTC_SCAN_START_HEIGHT is required; set it to the audited first monitored block height") }
	var n int64
	if _, err := fmt.Sscan(raw, &n); err != nil || n < 0 || fmt.Sprint(n) != strings.TrimSpace(raw) { return 0, errors.New("BTC_SCAN_START_HEIGHT must be a non-negative integer") }
	return n, nil
}
