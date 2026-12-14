package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const bitcoinMainnetGenesis = "000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f"

type rpcClient struct { url, user, pass, token string; client *http.Client }
type rpcRequest struct { JSONRPC string `json:"jsonrpc"`; ID string `json:"id"`; Method string `json:"method"`; Params any `json:"params"` }
type rpcResponse struct { Result json.RawMessage `json:"result"`; Error *struct { Code int `json:"code"`; Message string `json:"message"` } `json:"error"` }
type config struct { rpc rpcClient; apiToken string; minConfirmations int64; scripts map[string]bool; dynamicScripts map[string]bool; scriptsMu *sync.RWMutex }
func scriptEnabled(cfg config, script string) bool {
 if cfg.scripts[script] { return true }
 if cfg.scriptsMu == nil { return false }
 cfg.scriptsMu.RLock(); defer cfg.scriptsMu.RUnlock()
 return cfg.dynamicScripts[script]
}
func scriptCount(cfg config) int {
 if cfg.scriptsMu == nil { return len(cfg.scripts) }
 cfg.scriptsMu.RLock(); defer cfg.scriptsMu.RUnlock()
 return len(cfg.scripts)+len(cfg.dynamicScripts)
}

func (r rpcClient) call(ctx context.Context, method string, params any, out any) error {
	body, _ := json.Marshal(rpcRequest{JSONRPC:"1.0", ID:"btc-observer", Method:method, Params:params})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url, bytes.NewReader(body)); if err != nil { return err }
	if r.token != "" { req.Header.Set("x-token", r.token) } else { req.SetBasicAuth(r.user, r.pass) }; req.Header.Set("Content-Type","application/json")
	resp, err := r.client.Do(req); if err != nil { return err }; defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (32<<20)+1)); if err != nil { return fmt.Errorf("read Bitcoin RPC %s response: %w", method, err) }
	if len(raw) > 32<<20 { return fmt.Errorf("Bitcoin RPC %s response exceeded 32 MiB safety limit", method) }
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusTooManyRequests {
			retryAfter := strings.TrimSpace(resp.Header.Get("Retry-After"))
			if retryAfter != "" { return fmt.Errorf("Bitcoin RPC HTTP status 429 (provider Retry-After: %s)", retryAfter) }
		}
		return fmt.Errorf("Bitcoin RPC HTTP status %d", resp.StatusCode)
	}
	var envelope rpcResponse; if err=json.Unmarshal(raw,&envelope); err != nil { return fmt.Errorf("Bitcoin RPC %s returned invalid or truncated JSON (%d bytes): %w", method, len(raw), err) }
	if envelope.Error != nil { return fmt.Errorf("Bitcoin RPC %s (%d)", envelope.Error.Message, envelope.Error.Code) }
	if out == nil { return nil }; if err=json.Unmarshal(envelope.Result,out); err != nil { return fmt.Errorf("decode Bitcoin RPC %s result (%d bytes): %w", method, len(envelope.Result), err) }; return nil
}

func envRequired(k string) string { v:=strings.TrimSpace(os.Getenv(k)); if v=="" { log.Fatalf("required environment variable %s is missing",k) }; return v }
func amountToSats(v json.Number) (int64,error) {
	s:=v.String(); if strings.HasPrefix(s,"-") { return 0,errors.New("negative output value") }
	parts:=strings.Split(s,"."); if len(parts)>2 { return 0,errors.New("invalid BTC amount") }
	frac:=""; if len(parts)==2 { frac=parts[1] }; if len(frac)>8 { return 0,errors.New("BTC amount has more than 8 decimals") }
	frac+=strings.Repeat("0",8-len(frac)); whole:=parts[0]; if whole=="" { whole="0" }
	n,ok:=new(big.Int).SetString(whole+frac,10); if !ok || !n.IsInt64() { return 0,errors.New("BTC amount out of range") }; return n.Int64(),nil
}
func authorized(next http.Handler, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		got:=strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer ")
		if got=="" || subtle.ConstantTimeCompare([]byte(got),[]byte(token))!=1 { http.Error(w,"unauthorized",http.StatusUnauthorized); return }
		next.ServeHTTP(w,r)
	})
}
func writeJSON(w http.ResponseWriter,status int,v any) { w.Header().Set("Content-Type","application/json"); w.WriteHeader(status); _=json.NewEncoder(w).Encode(v) }

func main() {
	rpcURL:=strings.TrimSpace(os.Getenv("BTC_CORE_RPC_URL")); if rpcURL=="" { rpcURL=strings.TrimSpace(os.Getenv("BITCOIN_RPC_URL")) }; if rpcURL=="" { log.Fatal("BTC_CORE_RPC_URL or BITCOIN_RPC_URL is required") }; rpcToken:=strings.TrimSpace(os.Getenv("BITCOIN_RPC_TOKEN")); rpcUser:=strings.TrimSpace(os.Getenv("BTC_CORE_RPC_USER")); rpcPass:=os.Getenv("BTC_CORE_RPC_PASSWORD"); if rpcToken=="" && (rpcUser=="" || rpcPass=="") { log.Fatal("configure BITCOIN_RPC_TOKEN (QuickNode x-token) or both BTC_CORE_RPC_USER and BTC_CORE_RPC_PASSWORD") }; cfg:=config{rpc:rpcClient{url:rpcURL,user:rpcUser,pass:rpcPass,token:rpcToken,client:&http.Client{Timeout:12*time.Second}},apiToken:envRequired("OBSERVER_API_TOKEN"),scripts:map[string]bool{},dynamicScripts:map[string]bool{},scriptsMu:&sync.RWMutex{}}
	cfg.minConfirmations=1
	if raw:=os.Getenv("BTC_MIN_CONFIRMATIONS"); raw!="" { n,e:=strconv.ParseInt(raw,10,64); if e!=nil || n<1 { log.Fatal("BTC_MIN_CONFIRMATIONS must be a positive integer") }; cfg.minConfirmations=n }
	for _,s:=range strings.Split(os.Getenv("BTC_BRIDGE_SCRIPTS"),",") { s=strings.ToLower(strings.TrimSpace(s)); if s!="" { if _,e:=hex.DecodeString(s); e!=nil || len(s)%2!=0 { log.Fatal("BTC_BRIDGE_SCRIPTS must contain comma-separated scriptPubKey hex values") }; cfg.scripts[s]=true } }
	if scriptCount(cfg)==0 { log.Printf("WARNING: no BTC_BRIDGE_SCRIPTS configured; observer remains read-only and all deposit observations are disabled") }

	remoteStore, storeErr := newS3ObjectStoreFromEnv()
	if storeErr != nil { log.Fatalf("configure durable S3 observation store: %v", storeErr) }
	observerObjectStore = remoteStore
	if observerObjectStore != nil {
		if err := observerObjectStore.checkReadWrite(); err != nil { log.Fatalf("durable Railway object-storage verification failed: %v", err) }
		log.Printf("durable Railway object-storage journal read/write verified")
	}
	journalPath:=strings.TrimSpace(os.Getenv("OBSERVER_JOURNAL_PATH"))
	if journalPath=="" { journalPath="/data/events.jsonl" }
	journal,err:=openEventJournal(journalPath); if err!=nil { log.Fatalf("open durable observation journal: %v",err) }; defer journal.close()

	var statusMu sync.Mutex
	var cachedStatus map[string]any
	var cachedStatusAt time.Time
	var cachedStatusError string
	var cachedStatusAttemptAt time.Time
	const statusCacheTTL = 15 * time.Second
	const statusFailureCacheTTL = 60 * time.Second
	status:=func(ctx context.Context)(map[string]any,error) {
		statusMu.Lock()
		defer statusMu.Unlock()
		if cachedStatus != nil && time.Since(cachedStatusAt) < statusCacheTTL {
			return cachedStatus,nil
		}
		if cachedStatusError != "" && time.Since(cachedStatusAttemptAt) < statusFailureCacheTTL {
			return nil,errors.New(cachedStatusError)
		}
		cachedStatusAttemptAt = time.Now()
		info,genesis,e:=cfg.rpc.verifyMainnet(ctx)
		if e!=nil { cachedStatusError=e.Error(); return nil,e }
		cachedStatusError = ""
		cachedStatus=map[string]any{"network":"main","genesis_hash":genesis,"blocks":info.Blocks,"headers":info.Headers,"best_block_hash":info.BestBlockHash,"synced":true,"mode":"read_only","status_cache_ttl_seconds":15}
		cachedStatusAt=time.Now()
		return cachedStatus,nil
	}

	mux:=http.NewServeMux()
	mux.HandleFunc("/healthz",func(w http.ResponseWriter,r *http.Request){ writeJSON(w,200,map[string]string{"status":"ok","mode":"read_only"}) })
	protected:=http.NewServeMux()
	protected.HandleFunc("/bridge/btc/events",func(w http.ResponseWriter,r *http.Request){ if r.Method!=http.MethodGet { http.Error(w,"GET required",405); return }; writeJSON(w,200,map[string]any{"events":journal.snapshot(),"credit_created":false,"withdrawal_enabled":false}) })
	protected.HandleFunc("/bridge/btc/reserve/utxos",func(w http.ResponseWriter,r *http.Request){
		if r.Method!=http.MethodGet { http.Error(w,"GET required",http.StatusMethodNotAllowed); return }
		ctx,cancel:=context.WithTimeout(r.Context(),45*time.Second); defer cancel()
		netState,e:=status(ctx)
		if e!=nil { writeJSON(w,503,map[string]any{"state":"node_unavailable_or_network_mismatch","error":e.Error(),"withdrawal_enabled":false}); return }
		type utxo struct {
			TxID string `json:"txid"`
			Vout uint32 `json:"vout"`
			AmountSatoshis int64 `json:"amount_satoshis"`
			Confirmations int64 `json:"confirmations"`
			ScriptPubKey string `json:"script_pub_key"`
			Spendable bool `json:"spendable"`
		}
		const maxRecords=2000
		events:=journal.snapshot()
		inventory:=make([]utxo,0)
		var total int64
		checked:=0
		for _,ev:=range events {
			if checked>=maxRecords { break }
			if ev.State!="confirmed_observation" || !ev.ProofVerified || ev.Confirmations<cfg.minConfirmations || !scriptEnabled(cfg, ev.ScriptPubKey) { continue }
			checked++
			var raw json.RawMessage
			if e=cfg.rpc.call(ctx,"gettxout",[]any{ev.TxID,ev.Vout,true},&raw); e!=nil {
				writeJSON(w,503,map[string]any{"state":"utxo_check_incomplete","error":"Bitcoin Core gettxout check failed; inventory is not authoritative","checked":checked,"withdrawal_enabled":false}); return
			}
			if len(raw)==0 || string(raw)=="null" { continue }
			var out struct {
				BestBlock string `json:"bestblock"`
				Confirmations int64 `json:"confirmations"`
				Value json.Number `json:"value"`
				ScriptPubKey struct { Hex string `json:"hex"` } `json:"scriptPubKey"`
			}
			if e=json.Unmarshal(raw,&out); e!=nil { writeJSON(w,503,map[string]any{"state":"utxo_response_invalid","withdrawal_enabled":false}); return }
			if strings.ToLower(out.ScriptPubKey.Hex)!=ev.ScriptPubKey || out.Confirmations<cfg.minConfirmations { continue }
			sats,e:=amountToSats(out.Value); if e!=nil || sats<=0 { continue }
			if total>int64(^uint64(0)>>1)-sats { writeJSON(w,503,map[string]any{"state":"utxo_total_overflow","withdrawal_enabled":false}); return }
			total+=sats
			inventory=append(inventory,utxo{TxID:ev.TxID,Vout:ev.Vout,AmountSatoshis:sats,Confirmations:out.Confirmations,ScriptPubKey:ev.ScriptPubKey,Spendable:false})
		}
		writeJSON(w,200,map[string]any{
			"state":"read_only_observed_utxo_inventory",
			"network":netState["network"],
			"genesis_hash":netState["genesis_hash"],
			"inventory_scope":"only previously observed outputs paying configured BTC_BRIDGE_SCRIPTS",
			"checked_observations":checked,
			"truncated":checked>=maxRecords,
			"utxo_count":len(inventory),
			"total_satoshis":total,
			"utxos":inventory,
			"spendable_verified":false,
			"withdrawal_enabled":false,
			"note":"This is a read-only snapshot, not a complete reserve proof or signing authorization. Outputs outside the observer journal are not included.",
		})
	})
	protected.HandleFunc("/bridge/btc/status",func(w http.ResponseWriter,r *http.Request){ ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second); defer cancel(); v,e:=status(ctx); if e!=nil { writeJSON(w,503,map[string]any{"state":"node_unavailable_or_network_mismatch","error":e.Error()}); return }; writeJSON(w,200,v) })
	protected.HandleFunc("/bridge/btc/broadcast",func(w http.ResponseWriter,r *http.Request){
		if r.Method!=http.MethodPost { http.Error(w,"POST required",http.StatusMethodNotAllowed); return }
		var input struct { RawTxHex string `json:"raw_tx_hex"` }
		decoder:=json.NewDecoder(http.MaxBytesReader(w,r.Body,400*1024+1024)); decoder.DisallowUnknownFields()
		if err:=decoder.Decode(&input); err!=nil { writeJSON(w,400,map[string]any{"error":"invalid broadcast request"}); return }
		if input.RawTxHex=="" { writeJSON(w,400,map[string]any{"error":"raw_tx_hex is required"}); return }
		ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second); defer cancel()
		txid,err:=cfg.rpc.broadcastMainnet(ctx,input.RawTxHex)
		if err!=nil { writeJSON(w,503,map[string]any{"state":"broadcast_rejected","network":"unverified","error":err.Error(),"broadcast":false}); return }
		writeJSON(w,200,map[string]any{"state":"broadcast_submitted","network":"main","txid":txid,"broadcast":true})
	})
	protected.HandleFunc("/bridge/btc/observe",func(w http.ResponseWriter,r *http.Request){
		if r.Method!=http.MethodPost { http.Error(w,"POST required",405); return }
		if len(cfg.scripts)==0 { writeJSON(w,503,map[string]any{"state":"bridge_scripts_not_configured","credit_created":false,"withdrawal_enabled":false}); return }
		var input struct { TxID string `json:"txid"`; Vout uint32 `json:"vout"` }
		d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096)); d.DisallowUnknownFields()
		if e:=d.Decode(&input); e!=nil { http.Error(w,"invalid request",400); return }
		if len(input.TxID)!=64 { http.Error(w,"txid must be 64 hexadecimal characters",400); return }
		if _,e:=hex.DecodeString(input.TxID); e!=nil { http.Error(w,"invalid txid",400); return }
		ctx,cancel:=context.WithTimeout(r.Context(),30*time.Second); defer cancel()
		netState,e:=status(ctx); if e!=nil { writeJSON(w,503,map[string]any{"state":"node_unavailable_or_network_mismatch","error":e.Error()}); return }
		var tx struct { TxID string `json:"txid"`; Hash string `json:"hash"`; BlockHash string `json:"blockhash"`; Confirmations int64 `json:"confirmations"`; Vout []struct { N uint32 `json:"n"`; Value json.Number `json:"value"`; ScriptPubKey struct { Hex string `json:"hex"` } `json:"scriptPubKey"` } `json:"vout"` }
		if e=cfg.rpc.call(ctx,"getrawtransaction",[]any{strings.ToLower(input.TxID),true},&tx); e!=nil { writeJSON(w,404,map[string]any{"state":"not_found_or_not_indexed"}); return }
		if tx.TxID!=strings.ToLower(input.TxID) || tx.BlockHash=="" { writeJSON(w,200,map[string]any{"state":"unconfirmed_or_unmined","txid":input.TxID}); return }
		var header struct { Confirmations int64 `json:"confirmations"`; Height int64 `json:"height"`; Hash string `json:"hash"` }
		if e=cfg.rpc.call(ctx,"getblockheader",[]any{tx.BlockHash,true},&header); e!=nil || header.Confirmations<1 || header.Hash!=tx.BlockHash {
			if prev,ok:=journal.lookup(strings.ToLower(input.TxID),input.Vout); ok && prev.State=="confirmed_observation" {
				_ = journal.record(bridgeObservation{TxID:strings.ToLower(input.TxID),Vout:input.Vout,State:"reorged",BlockHash:tx.BlockHash,Confirmations:0,AmountSatoshis:prev.AmountSatoshis,ScriptPubKey:prev.ScriptPubKey,ProofVerified:false})
			}
			writeJSON(w,200,map[string]any{"state":"reorged_or_not_on_active_chain","txid":input.TxID}); return
		}
		var proof string
		if e=cfg.rpc.call(ctx,"gettxoutproof",[]any{[]string{input.TxID},tx.BlockHash},&proof); e!=nil { writeJSON(w,503,map[string]any{"state":"proof_unavailable"}); return }
		var verified []string
		if e=cfg.rpc.call(ctx,"verifytxoutproof",[]any{proof},&verified); e!=nil { writeJSON(w,503,map[string]any{"state":"proof_verification_failed"}); return }
		found:=false; for _,id:=range verified { if strings.EqualFold(id,input.TxID) { found=true } }; if !found { writeJSON(w,503,map[string]any{"state":"proof_does_not_commit_to_transaction"}); return }
		for _,o:=range tx.Vout { if o.N==input.Vout {
			script:=strings.ToLower(o.ScriptPubKey.Hex); if !scriptEnabled(cfg, script) { writeJSON(w,200,map[string]any{"state":"rejected_wrong_output_script","txid":input.TxID,"vout":input.Vout}); return }
			sats,e:=amountToSats(o.Value); if e!=nil { writeJSON(w,422,map[string]any{"state":"invalid_amount"}); return }
			state:="confirming"; if header.Confirmations>=cfg.minConfirmations { state="confirmed_observation" }
			ev:=bridgeObservation{TxID:strings.ToLower(input.TxID),Vout:input.Vout,State:state,BlockHash:tx.BlockHash,BlockHeight:header.Height,Confirmations:header.Confirmations,AmountSatoshis:sats,ScriptPubKey:script,ProofVerified:true}
			if e=journal.record(ev); e!=nil { writeJSON(w,503,map[string]any{"state":"journal_write_failed","credit_created":false}); return }
			writeJSON(w,200,map[string]any{"state":state,"network":netState["network"],"genesis_hash":netState["genesis_hash"],"txid":input.TxID,"vout":input.Vout,"block_hash":tx.BlockHash,"block_height":header.Height,"confirmations":header.Confirmations,"amount_satoshis":sats,"script_pub_key":script,"proof_verified":true,"credit_created":false,"withdrawal_enabled":false}); return
		} }
		writeJSON(w,404,map[string]any{"state":"vout_not_found"})
	})
	mux.Handle("/api/",authorized(protected,cfg.apiToken))
	mux.Handle("/bridge/",authorized(protected,cfg.apiToken))
	mux.Handle("/",http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){ http.NotFound(w,r) }))
	port:=strings.TrimSpace(os.Getenv("PORT"))
	if port=="" { port="8080" }
	portNumber,portErr:=strconv.Atoi(port)
	if portErr!=nil || portNumber<1 || portNumber>65535 { log.Fatal("PORT must be a valid TCP port between 1 and 65535") }
	addr:=fmt.Sprintf(":%d",portNumber)
	go runBlockScanner(context.Background(),cfg,journal)
	server:=&http.Server{Addr:addr,Handler:mux,ReadHeaderTimeout:5*time.Second}
	log.Printf("read-only Bitcoin Mainnet observer listening on %s",addr)
	log.Fatal(server.ListenAndServe())
}
