package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const mainnetGenesis = "000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f"

type rpcClient struct {
	url, user, pass, token string
	http *http.Client
	id atomic.Uint64
}
type rpcRequest struct { JSONRPC string `json:"jsonrpc"`; ID uint64 `json:"id"`; Method string `json:"method"`; Params any `json:"params"` }
type rpcResponse struct { Result json.RawMessage `json:"result"`; Error *struct { Code int `json:"code"`; Message string `json:"message"` } `json:"error"` }
func (c *rpcClient) call(ctx context.Context, method string, params any, out any) error {
	body, _ := json.Marshal(rpcRequest{JSONRPC:"1.0", ID:c.id.Add(1), Method:method, Params:params})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body)); if err != nil { return err }
	if c.user!="" || c.pass!="" { req.SetBasicAuth(c.user,c.pass) }; if c.token!="" { req.Header.Set("x-token",c.token) }; req.Header.Set("Content-Type","application/json")
	res, err := c.http.Do(req); if err != nil { return err }; defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20)); if err != nil { return err }
	if res.StatusCode != http.StatusOK { return fmt.Errorf("Bitcoin RPC HTTP status %d",res.StatusCode) }
	var rr rpcResponse; if err=json.Unmarshal(b,&rr); err != nil { return err }
	if rr.Error != nil { return fmt.Errorf("Bitcoin RPC %d: %s",rr.Error.Code,rr.Error.Message) }
	if out == nil { return nil }; return json.Unmarshal(rr.Result,out)
}
type chainInfo struct { Chain string `json:"chain"`; Blocks int64 `json:"blocks"`; Headers int64 `json:"headers"`; BestBlockHash string `json:"bestblockhash"`; InitialBlockDownload bool `json:"initialblockdownload"`; VerificationProgress float64 `json:"verificationprogress"` }
type txInfo struct { TxID string `json:"txid"`; Hash string `json:"hash"`; BlockHash string `json:"blockhash"`; Confirmations int64 `json:"confirmations"`; Vout []struct { Value json.Number `json:"value"`; N uint32 `json:"n"`; ScriptPubKey struct { Hex string `json:"hex"` } `json:"scriptPubKey"` } `json:"vout"` }
type server struct { rpc *rpcClient; token string; minConf int64 }
func (s *server) identity(ctx context.Context) (chainInfo,error) {
	var info chainInfo
	if s.rpc==nil { return info,errors.New("Bitcoin Core Mainnet RPC is not configured") }
	if err:=s.rpc.call(ctx,"getblockchaininfo",[]any{},&info); err!=nil { return info,err }
	if info.Chain!="main" { return info,fmt.Errorf("wrong Bitcoin network: %s",info.Chain) }
	var genesis string
	if err:=s.rpc.call(ctx,"getblockhash",[]any{0},&genesis); err!=nil { return info,err }
	if !strings.EqualFold(genesis,mainnetGenesis) { return info,errors.New("Bitcoin Mainnet genesis hash mismatch") }
	if info.InitialBlockDownload { return info,errors.New("Bitcoin Core is still in initial block download") }
	return info,nil
}
func (s *server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter,r *http.Request) {
		if s.token=="" { http.Error(w,"observer API token is not configured",http.StatusServiceUnavailable); return }; if r.Header.Get("Authorization")!="Bearer "+s.token { http.Error(w,"unauthorized",http.StatusUnauthorized); return }
		next(w,r)
	}
}
func jsonOut(w http.ResponseWriter, status int, v any) { w.Header().Set("Content-Type","application/json"); w.Header().Set("Cache-Control","no-store"); w.WriteHeader(status); _=json.NewEncoder(w).Encode(v) }
func (s *server) health(w http.ResponseWriter,r *http.Request) { if r.Method!=http.MethodGet { http.Error(w,"GET required",405); return }; jsonOut(w,200,map[string]any{"ok":true,"service":"btc-mainnet-observer","mode":"read-only"}) }
func (s *server) status(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodGet { http.Error(w,"GET required",405); return }
	ctx,cancel:=context.WithTimeout(r.Context(),10*time.Second); defer cancel()
	info,err:=s.identity(ctx); if err!=nil { jsonOut(w,503,map[string]any{"ok":false,"error":err.Error()}); return }
	jsonOut(w,200,map[string]any{"ok":true,"network":"main","genesis_hash":mainnetGenesis,"height":info.Blocks,"headers":info.Headers,"best_block_hash":info.BestBlockHash,"verification_progress":info.VerificationProgress,"mode":"read-only; no mint/sign/broadcast"})
}
type observeRequest struct { TxID string `json:"txid"`; BlockHash string `json:"block_hash"`; Vout uint32 `json:"vout"`; ScriptPubKey string `json:"script_pub_key"` }
func validHex(s string) bool { if s=="" || len(s)%2!=0 { return false }; for _,ch:=range s { if !((ch>='0' && ch<='9') || (ch>='a' && ch<='f') || (ch>='A' && ch<='F')) { return false } }; return true }
func satoshis(n json.Number) (int64,error) {
	r,ok:=new(big.Rat).SetString(n.String()); if !ok { return 0,errors.New("invalid BTC amount") }
	r.Mul(r,big.NewRat(100000000,1)); if !r.IsInt() || !r.Num().IsInt64() { return 0,errors.New("BTC amount is not an exact satoshi value") }; return r.Num().Int64(),nil
}
func (s *server) observe(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodPost { http.Error(w,"POST required",405); return }
	r.Body=http.MaxBytesReader(w,r.Body,16<<10); defer r.Body.Close()
	var in observeRequest; dec:=json.NewDecoder(r.Body); dec.DisallowUnknownFields()
	if err:=dec.Decode(&in); err!=nil { http.Error(w,"invalid JSON",400); return }
	if len(in.TxID)!=64 || !validHex(in.TxID) { http.Error(w,"txid must be 64 hex characters",400); return }
	if len(in.BlockHash)!=64 || !validHex(in.BlockHash) { http.Error(w,"block_hash must be 64 hex characters",400); return }
	if !validHex(in.ScriptPubKey) { http.Error(w,"script_pub_key must be non-empty even-length hex",400); return }
	ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second); defer cancel()
	info,err:=s.identity(ctx); if err!=nil { jsonOut(w,503,map[string]any{"state":"node_unavailable_or_network_mismatch","error":err.Error()}); return }
	var tx txInfo
	if err=s.rpc.call(ctx,"getrawtransaction",[]any{strings.ToLower(in.TxID),true,strings.ToLower(in.BlockHash)},&tx); err!=nil { jsonOut(w,502,map[string]any{"state":"transaction_unavailable","error":err.Error()}); return }
	if tx.BlockHash=="" || !strings.EqualFold(tx.BlockHash,in.BlockHash) || tx.Confirmations<=0 { jsonOut(w,200,map[string]any{"state":"unconfirmed","txid":in.TxID,"confirmations":0,"credit_eligible":false}); return }
	var activeHash string
	if err=s.rpc.call(ctx,"getblockhash",[]any{info.Blocks-tx.Confirmations+1},&activeHash); err!=nil || !strings.EqualFold(activeHash,tx.BlockHash) { jsonOut(w,200,map[string]any{"state":"reorged_or_not_active","txid":in.TxID,"credit_eligible":false}); return }
	found:=false; var amount int64
	for _,o:=range tx.Vout { if o.N==in.Vout && strings.EqualFold(o.ScriptPubKey.Hex,in.ScriptPubKey) { amount,err=satoshis(o.Value); if err!=nil { http.Error(w,"invalid output amount",502); return }; found=true; break } }
	if !found { jsonOut(w,200,map[string]any{"state":"output_script_or_vout_mismatch","txid":in.TxID,"credit_eligible":false}); return }
	var proof string
	if err=s.rpc.call(ctx,"gettxoutproof",[]any{[]string{in.TxID},tx.BlockHash},&proof); err!=nil { jsonOut(w,502,map[string]any{"state":"proof_unavailable","error":err.Error()}); return }
	var verified []string
	if err=s.rpc.call(ctx,"verifytxoutproof",[]any{proof},&verified); err!=nil { jsonOut(w,200,map[string]any{"state":"proof_invalid_or_reorged","credit_eligible":false}); return }
	ok:=false; for _,id:=range verified { if strings.EqualFold(id,in.TxID) { ok=true } }
	if !ok { jsonOut(w,200,map[string]any{"state":"proof_does_not_commit_to_txid","credit_eligible":false}); return }
	state:="confirming"; if tx.Confirmations>=s.minConf { state="confirmed_observation" }
	jsonOut(w,200,map[string]any{"state":state,"network":"main","txid":in.TxID,"vout":in.Vout,"amount_satoshis":amount,"script_pub_key":in.ScriptPubKey,"block_hash":tx.BlockHash,"confirmations":tx.Confirmations,"required_confirmations":s.minConf,"credit_eligible":false,"warning":"observation only; no candidate-chain credit, signing, or broadcast"})
}
type reserveScanRequest struct { Address string `json:"address"` }
type scanUTXO struct {
	TxID string `json:"txid"`
	Vout uint32 `json:"vout"`
	ScriptPubKey string `json:"scriptPubKey"`
	Amount json.Number `json:"amount"`
	Height int64 `json:"height"`
}
type scanResult struct { Success bool `json:"success"`; Height int64 `json:"height"`; BestBlock string `json:"bestblock"`; Unspents []scanUTXO `json:"unspents"` }
type txOutResult struct { BestBlock string `json:"bestblock"`; Confirmations int64 `json:"confirmations"`; Value json.Number `json:"value"`; ScriptPubKey struct { Hex string `json:"hex"` } `json:"scriptPubKey"` }

func (s *server) reserveScan(w http.ResponseWriter,r *http.Request) {
	if r.Method!=http.MethodPost { http.Error(w,"POST required",405); return }
	r.Body=http.MaxBytesReader(w,r.Body,4096); defer r.Body.Close()
	var in reserveScanRequest
	dec:=json.NewDecoder(r.Body); dec.DisallowUnknownFields()
	if err:=dec.Decode(&in); err!=nil { http.Error(w,"invalid JSON",400); return }
	a:=strings.TrimSpace(in.Address)
	if len(a)<26 || len(a)>90 || strings.ContainsAny(a," \t\r\n()") { http.Error(w,"invalid Bitcoin address",400); return }
	ctx,cancel:=context.WithTimeout(r.Context(),120*time.Second); defer cancel()
	info,err:=s.identity(ctx); if err!=nil { jsonOut(w,503,map[string]any{"ok":false,"error":err.Error()}); return }
	var scan scanResult
	if err=s.rpc.call(ctx,"scantxoutset",[]any{"start",[]string{"addr("+a+")"}},&scan); err!=nil {
		jsonOut(w,502,map[string]any{"ok":false,"error":"UTXO scan unavailable: "+err.Error(),"network":"main"}); return
	}
	if !scan.Success { jsonOut(w,503,map[string]any{"ok":false,"error":"Bitcoin Core did not complete the UTXO scan"}); return }
	type event struct {
		TxID string `json:"txid"`; Vout uint32 `json:"vout"`; State string `json:"state"`
		BlockHash string `json:"block_hash"`; BlockHeight int64 `json:"block_height"`
		Confirmations int64 `json:"confirmations"`; AmountSatoshis int64 `json:"amount_satoshis"`
		ScriptPubKey string `json:"script_pub_key"`; ProofVerified bool `json:"proof_verified"`
		ObservedAt string `json:"observed_at"`
	}
	events:=make([]event,0,len(scan.Unspents))
	for _,u:=range scan.Unspents {
		if len(u.TxID)!=64 || !validHex(u.TxID) || !validHex(u.ScriptPubKey) || u.Height<0 { continue }
		var out *txOutResult
		if err=s.rpc.call(ctx,"gettxout",[]any{u.TxID,u.Vout,true},&out); err!=nil || out==nil { continue }
		if !strings.EqualFold(out.ScriptPubKey.Hex,u.ScriptPubKey) { continue }
		amount,e:=satoshis(out.Value); if e!=nil || amount<=0 { continue }
		var blockHash string
		if err=s.rpc.call(ctx,"getblockhash",[]any{u.Height},&blockHash); err!=nil { continue }
		var tx txInfo
		if err=s.rpc.call(ctx,"getrawtransaction",[]any{u.TxID,true,blockHash},&tx); err!=nil || tx.Confirmations<=0 || !strings.EqualFold(tx.BlockHash,blockHash) { continue }
		var proof string
		if err=s.rpc.call(ctx,"gettxoutproof",[]any{[]string{u.TxID},blockHash},&proof); err!=nil { continue }
		var verified []string
		if err=s.rpc.call(ctx,"verifytxoutproof",[]any{proof},&verified); err!=nil { continue }
		proofOK:=false
		for _,id:=range verified { if strings.EqualFold(id,u.TxID) { proofOK=true; break } }
		if !proofOK { continue }
		state:="confirming"; if tx.Confirmations>=s.minConf { state="confirmed_observation" }
		events=append(events,event{TxID:strings.ToLower(u.TxID),Vout:u.Vout,State:state,BlockHash:blockHash,BlockHeight:u.Height,Confirmations:tx.Confirmations,AmountSatoshis:amount,ScriptPubKey:strings.ToLower(u.ScriptPubKey),ProofVerified:true,ObservedAt:time.Now().UTC().Format(time.RFC3339Nano)})
	}
	jsonOut(w,200,map[string]any{"ok":true,"network":"main","height":info.Blocks,"best_block_hash":info.BestBlockHash,"scan_height":scan.Height,"utxo_count":len(events),"events":events,"complete":len(events)==len(scan.Unspents)})
}
func main() {
	raw:=os.Getenv("BITCOIN_RPC_URL"); user:=os.Getenv("BITCOIN_RPC_USER"); pass:=os.Getenv("BITCOIN_RPC_PASSWORD"); token:=os.Getenv("OBSERVER_API_TOKEN"); rpcToken:=os.Getenv("BITCOIN_RPC_TOKEN")
	minConf:=int64(6); if v:=os.Getenv("OBSERVER_CONFIRMATIONS"); v!="" { n,e:=strconv.ParseInt(v,10,64); if e!=nil || n<1 || n>10000 { log.Fatal("OBSERVER_CONFIRMATIONS must be 1..10000") }; minConf=n }
	s:=&server{token:token,minConf:minConf}
	if raw!="" && ((user=="" && pass=="") || (user!="" && pass!="")) {
		u,err:=url.Parse(raw); if err!=nil || (u.Scheme!="https" && !(u.Scheme=="http" && (strings.HasSuffix(u.Hostname(),".railway.internal") || net.ParseIP(u.Hostname())!=nil && net.ParseIP(u.Hostname()).IsPrivate()))) { log.Fatal("RPC URL must use HTTPS or a private Railway/private-IP endpoint") }
		if u.User!=nil { log.Fatal("put RPC credentials in separate environment variables, not the URL") }
		s.rpc=&rpcClient{url:raw,user:user,pass:pass,token:rpcToken,http:&http.Client{Timeout:12*time.Second}}
		ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second)
		if _,err=s.identity(ctx); err!=nil { log.Printf("observer is running in safe unconfigured mode; Mainnet verification pending: %v",err) }
		cancel()
	} else { log.Printf("observer is running in safe unconfigured mode; configure HTTPS Bitcoin Mainnet RPC URL, BITCOIN_RPC_TOKEN (if required), and OBSERVER_API_TOKEN") }
	mux:=http.NewServeMux(); mux.HandleFunc("/health",s.health); mux.HandleFunc("/status",s.auth(s.status)); mux.HandleFunc("/observe",s.auth(s.observe)); mux.HandleFunc("/reserve/scan",s.auth(s.reserveScan))
	addr:=os.Getenv("PORT"); if addr=="" { addr="8090" }; if !strings.Contains(addr,":") { addr=":"+addr }
	log.Printf("read-only Bitcoin Mainnet observer listening on %s",addr)
	log.Fatal(http.ListenAndServe(addr,mux))
}