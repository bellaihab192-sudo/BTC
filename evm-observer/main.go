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
	"math/big"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const transferTopic = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"

type rpc struct { url, token string; client *http.Client }
type rpcEnvelope struct { JSONRPC string `json:"jsonrpc"`; ID int `json:"id"`; Method string `json:"method"`; Params any `json:"params"` }
type rpcResult struct { Result json.RawMessage `json:"result"`; Error *struct { Code int `json:"code"`; Message string `json:"message"` } `json:"error"` }
func (r rpc) call(ctx context.Context, method string, params any, out any) error {
	body, _ := json.Marshal(rpcEnvelope{JSONRPC:"2.0", ID:1, Method:method, Params:params})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url, bytes.NewReader(body)); if err != nil { return err }
	req.Header.Set("Content-Type","application/json"); if r.token != "" { req.Header.Set("x-api-key",r.token) }
	resp, err := r.client.Do(req); if err != nil { return err }; defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20)); if err != nil { return err }
	if resp.StatusCode != http.StatusOK { return fmt.Errorf("EVM RPC HTTP status %d",resp.StatusCode) }
	var env rpcResult; if err=json.Unmarshal(raw,&env); err != nil { return err }; if env.Error != nil { return fmt.Errorf("EVM RPC error %d",env.Error.Code) }
	if out == nil { return nil }; return json.Unmarshal(env.Result,out)
}
type adapter struct { rpc rpc; chainID, genesis string; contracts, recipients map[string]bool; confirmations uint64 }
type evmLog struct { Address string `json:"address"`; Topics []string `json:"topics"`; Data string `json:"data"`; BlockNumber string `json:"blockNumber"`; BlockHash string `json:"blockHash"`; TxHash string `json:"transactionHash"`; LogIndex string `json:"logIndex"`; Removed bool `json:"removed"` }
type block struct { Hash string `json:"hash"`; Number string `json:"number"` }
type observation struct { Network string `json:"network"`; ChainID string `json:"chain_id"`; GenesisHash string `json:"genesis_hash"`; Contract string `json:"contract"`; From string `json:"from"`; To string `json:"to"`; AmountBaseUnits string `json:"amount_base_units"`; TxHash string `json:"tx_hash"`; LogIndex string `json:"log_index"`; BlockNumber string `json:"block_number"`; BlockHash string `json:"block_hash"`; Confirmations uint64 `json:"confirmations"`; State string `json:"state"`; CreditCreated bool `json:"credit_created"` }
func cleanAddress(s string) (string,error) { s=strings.ToLower(strings.TrimSpace(s)); if len(s)!=42 || !strings.HasPrefix(s,"0x") { return "",errors.New("invalid EVM address") }; if _,e:=hex.DecodeString(s[2:]); e!=nil { return "",errors.New("invalid EVM address") }; return s,nil }
func topicAddress(s string) (string,error) { s=strings.TrimPrefix(strings.ToLower(s),"0x"); if len(s)!=64 { return "",errors.New("invalid indexed address topic") }; for _,c:=range s[:24] { if c!='0' { return "",errors.New("non-canonical indexed address") } }; return cleanAddress("0x"+s[24:]) }
func quantity(s string) (*big.Int,error) { if !strings.HasPrefix(s,"0x") { return nil,errors.New("invalid hex quantity") }; n,ok:=new(big.Int).SetString(s[2:],16); if !ok || n.Sign()<0 { return nil,errors.New("invalid hex quantity") }; return n,nil }
func (a adapter) identify(ctx context.Context) error {
	var id string; if err:=a.rpc.call(ctx,"eth_chainId",[]any{},&id); err!=nil { return err }; n,e:=quantity(id); if e!=nil || n.String()!=a.chainID { return errors.New("EVM chain ID mismatch") }
	var genesis block; if err:=a.rpc.call(ctx,"eth_getBlockByNumber",[]any{"0x0",false},&genesis); err!=nil { return err }; if !strings.EqualFold(genesis.Hash,a.genesis) { return errors.New("EVM genesis hash mismatch") }; return nil
}
func (a adapter) scan(ctx context.Context, from,to string) ([]observation,error) {
	if err:=a.identify(ctx); err!=nil { return nil,err }
	start,e:=quantity(from); if e!=nil { return nil,e }; end,e:=quantity(to); if e!=nil || end.Cmp(start)<0 || new(big.Int).Sub(end,start).Cmp(big.NewInt(1999))>0 { return nil,errors.New("scan range must be ordered and at most 2000 blocks") }
	var latestHex string; if err:=a.rpc.call(ctx,"eth_blockNumber",[]any{},&latestHex); err!=nil { return nil,err }; latest,e:=quantity(latestHex); if e!=nil { return nil,e }
	if end.Cmp(latest)>0 { return nil,errors.New("requested range exceeds latest block") }
	addrs:=make([]string,0,len(a.contracts)); for addr:=range a.contracts { addrs=append(addrs,addr) }
	var logs []evmLog
	filter:=map[string]any{"fromBlock":from,"toBlock":to,"address":addrs,"topics":[]any{transferTopic}}
	if err:=a.rpc.call(ctx,"eth_getLogs",[]any{filter},&logs); err!=nil { return nil,err }
	out:=make([]observation,0,len(logs))
	for _,l:=range logs {
		if l.Removed || len(l.Topics)!=3 || !a.contracts[strings.ToLower(l.Address)] { continue }
		fromAddr,e:=topicAddress(l.Topics[1]); if e!=nil { continue }; toAddr,e:=topicAddress(l.Topics[2]); if e!=nil || !a.recipients[toAddr] { continue }
		amount,e:=quantity(l.Data); if e!=nil { continue }; height,e:=quantity(l.BlockNumber); if e!=nil || height.Cmp(start)<0 || height.Cmp(end)>0 || height.Cmp(latest)>0 { continue }
		var canonical block; if e=a.rpc.call(ctx,"eth_getBlockByNumber",[]any{l.BlockNumber,false},&canonical); e!=nil { return nil,e }; if !strings.EqualFold(canonical.Hash,l.BlockHash) || !strings.EqualFold(canonical.Number,l.BlockNumber) { continue }
		depth:=new(big.Int).Sub(latest,height); depth.Add(depth,big.NewInt(1)); conf:=uint64(0); if depth.IsUint64() { conf=depth.Uint64() }
		state:="confirming"; if conf>=a.confirmations { state="confirmed_observation" }
		out=append(out,observation{Network:"evm",ChainID:a.chainID,GenesisHash:a.genesis,Contract:strings.ToLower(l.Address),From:fromAddr,To:toAddr,AmountBaseUnits:amount.String(),TxHash:l.TxHash,LogIndex:l.LogIndex,BlockNumber:l.BlockNumber,BlockHash:l.BlockHash,Confirmations:conf,State:state,CreditCreated:false})
	}
	return out,nil
}
func env(k string) string { return strings.TrimSpace(os.Getenv(k)) }
func list(raw string) map[string]bool { out:=map[string]bool{}; for _,v:=range strings.Split(raw,",") { if a,e:=cleanAddress(v); e==nil { out[a]=true } }; return out }
func main() {
	rpcURL:=env("EVM_RPC_URL"); token:=env("EVM_RPC_TOKEN"); api:=env("OBSERVER_API_TOKEN"); chain:=env("EVM_EXPECTED_CHAIN_ID"); genesis:=strings.ToLower(env("EVM_EXPECTED_GENESIS_HASH"))
	if !strings.HasPrefix(rpcURL,"https://") || api=="" || chain=="" || len(genesis)!=66 || !strings.HasPrefix(genesis,"0x") { panic("HTTPS EVM_RPC_URL, OBSERVER_API_TOKEN, EVM_EXPECTED_CHAIN_ID and EVM_EXPECTED_GENESIS_HASH are required") }
	if _,e:=hex.DecodeString(genesis[2:]); e!=nil { panic("invalid EVM_EXPECTED_GENESIS_HASH") }
	contracts,recipients:=list(env("EVM_TOKEN_CONTRACTS")),list(env("EVM_DEPOSIT_ADDRESSES")); if len(contracts)==0 || len(recipients)==0 { panic("EVM_TOKEN_CONTRACTS and EVM_DEPOSIT_ADDRESSES must contain verified addresses") }; store,e:=newStateStore(env("EVM_STATE_FILE")); if e!=nil { panic(e) }
	conf:=uint64(12); if raw:=env("EVM_MIN_CONFIRMATIONS"); raw!="" { n,e:=strconv.ParseUint(raw,10,64); if e!=nil || n==0 { panic("EVM_MIN_CONFIRMATIONS must be positive") }; conf=n }
	a:=adapter{rpc:rpc{url:rpcURL,token:token,client:&http.Client{Timeout:20*time.Second}},chainID:chain,genesis:genesis,contracts:contracts,recipients:recipients,confirmations:conf}
	mux:=http.NewServeMux(); mux.HandleFunc("/healthz",func(w http.ResponseWriter,r *http.Request){ w.Header().Set("Content-Type","application/json"); _,_=w.Write([]byte(`{"status":"ok","mode":"read_only"}`)) })
	mux.HandleFunc("/status",func(w http.ResponseWriter,r *http.Request){ ctx,cancel:=context.WithTimeout(r.Context(),15*time.Second); defer cancel(); if e:=a.identify(ctx); e!=nil { http.Error(w,"network identity verification failed",503); return }; w.Header().Set("Content-Type","application/json"); _=json.NewEncoder(w).Encode(map[string]any{"state":"network_verified_read_only","chain_id":chain,"genesis_hash":genesis,"deposits_enabled":false,"withdrawals_enabled":false}) })
	mux.HandleFunc("/events",func(w http.ResponseWriter,r *http.Request){ got:=strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer "); if got=="" || subtle.ConstantTimeCompare([]byte(got),[]byte(api))!=1 { http.Error(w,"unauthorized",401); return }; events,e:=store.Events(); if e!=nil { http.Error(w,"state unavailable",503); return }; w.Header().Set("Content-Type","application/json"); _=json.NewEncoder(w).Encode(map[string]any{"events":events,"credit_created":false}) }); mux.HandleFunc("/scan",func(w http.ResponseWriter,r *http.Request){
		if r.Method!=http.MethodPost { http.Error(w,"POST required",405); return }
		got:=strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer "); if got=="" || subtle.ConstantTimeCompare([]byte(got),[]byte(api))!=1 { http.Error(w,"unauthorized",401); return }
		var req struct { FromBlock string `json:"from_block"`; ToBlock string `json:"to_block"` }; d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096)); d.DisallowUnknownFields(); if d.Decode(&req)!=nil { http.Error(w,"invalid request",400); return }
		ctx,cancel:=context.WithTimeout(r.Context(),60*time.Second); defer cancel(); events,e:=a.scan(ctx,req.FromBlock,req.ToBlock); if e!=nil { http.Error(w,"scan verification failed",503); return }
		if e=store.ReplaceRange(req.FromBlock,req.ToBlock,events); e!=nil { http.Error(w,"durable state write failed",503); return }; w.Header().Set("Content-Type","application/json"); _=json.NewEncoder(w).Encode(map[string]any{"events":events,"persisted":true,"credit_created":false,"withdrawals_enabled":false})
	})
	port:=env("PORT"); if port=="" { port="8080" }; if _,e:=strconv.Atoi(port); e!=nil { panic("invalid PORT") }; server:=&http.Server{Addr:":"+port,Handler:mux,ReadHeaderTimeout:5*time.Second,ReadTimeout:15*time.Second,WriteTimeout:75*time.Second,IdleTimeout:60*time.Second}; _=server.ListenAndServe()
}
