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
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const transferTopic = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"

type rpcClient struct { url string; http *http.Client }
type rpcReq struct { JSONRPC string `json:"jsonrpc"`; ID int `json:"id"`; Method string `json:"method"`; Params any `json:"params"` }
type rpcResp struct { Result json.RawMessage `json:"result"`; Error *struct { Code int `json:"code"`; Message string `json:"message"` } `json:"error"` }
func (c rpcClient) call(ctx context.Context, method string, params any, out any) error {
	b,_:=json.Marshal(rpcReq{JSONRPC:"2.0",ID:1,Method:method,Params:params})
	req,e:=http.NewRequestWithContext(ctx,http.MethodPost,c.url,bytes.NewReader(b)); if e!=nil{return e}; req.Header.Set("Content-Type","application/json")
	resp,e:=c.http.Do(req); if e!=nil{return e}; defer resp.Body.Close()
	raw,e:=io.ReadAll(io.LimitReader(resp.Body,16<<20)); if e!=nil{return e}; if resp.StatusCode!=200{return fmt.Errorf("RPC HTTP %d",resp.StatusCode)}
	var env rpcResp; if e=json.Unmarshal(raw,&env);e!=nil{return e}; if env.Error!=nil{return fmt.Errorf("RPC %s (%d)",env.Error.Message,env.Error.Code)}
	if out==nil{return nil}; return json.Unmarshal(env.Result,out)
}
type chainConfig struct { Name string; ID int64; GenesisHash string; RPC rpcClient; Tokens map[string]bool }
type observation struct {
	ID string `json:"id"`; Chain string `json:"chain"`; ChainID int64 `json:"chain_id"`
	NetworkGenesis string `json:"network_genesis"`; AssetKey string `json:"asset_key"`
	RequiredConfirmations uint64 `json:"required_confirmations"`; FinalityMode string `json:"finality_mode"`
	Kind string `json:"kind"`; TxHash string `json:"tx_hash"`; LogIndex string `json:"log_index,omitempty"`
	BlockNumber uint64 `json:"block_number"`; BlockHash string `json:"block_hash"`
	From string `json:"from"`; To string `json:"to"`; AssetContract string `json:"asset_contract,omitempty"`
	AmountRaw string `json:"amount_raw"`; Confirmations uint64 `json:"confirmations"`; State string `json:"state"`
}
type state struct { Cursors map[int64]uint64 `json:"cursors"`; Hashes map[string]string `json:"hashes"`; Events map[string]observation `json:"events"` }
type app struct { mu sync.RWMutex; chains []chainConfig; deposit string; minConf uint64; path,token string; st state }
func env(k string) string { return strings.TrimSpace(os.Getenv(k)) }
func required(k string) string { v:=env(k); if v==""{log.Fatalf("missing required environment variable %s",k)}; return v }
func validHash(v string) bool {
 if len(v)!=66 || !strings.HasPrefix(strings.ToLower(v),"0x") { return false }
 _,err:=hex.DecodeString(v[2:])
 return err==nil
}
func validAddress(v string) bool {
 if len(v)!=42 || !strings.HasPrefix(v,"0x") { return false }
 _,err:=hex.DecodeString(v[2:]); return err==nil
}
func parseTokens(raw string) map[string]bool { m:=map[string]bool{}; for _,v:=range strings.Split(raw,","){v=strings.ToLower(strings.TrimSpace(v));if v!="" {if !validAddress(v){log.Fatalf("invalid token contract in allowlist")};m[v]=true}};return m }
func hexUint(s string)(uint64,error){ n:=new(big.Int); if _,ok:=n.SetString(strings.TrimPrefix(s,"0x"),16);!ok||!n.IsUint64(){return 0,errors.New("invalid hex quantity")};return n.Uint64(),nil }
func topicAddress(topic string) string { s:=strings.TrimPrefix(strings.ToLower(topic),"0x"); if len(s)!=64{return ""}; if _,err:=hex.DecodeString(s);err!=nil{return ""}; return "0x"+s[24:] }
func hexAmount(s string) string { n,err:=parseHexAmount(s); if err!=nil{return "0"}; return n }
func parseERC20Amount(s string) (string,error) {
 s=strings.TrimSpace(s)
 if len(s)!=66 || !strings.HasPrefix(strings.ToLower(s),"0x") { return "",errors.New("ERC-20 Transfer data must be exactly one 32-byte uint256 word") }
 return parseHexAmount(s)
}
func parseHexAmount(s string) (string,error) {
 s=strings.TrimSpace(s)
 if !strings.HasPrefix(strings.ToLower(s),"0x") { return "",errors.New("hex quantity must have 0x prefix") }
 raw:=strings.TrimPrefix(strings.ToLower(s),"0x")
 if raw=="" { return "",errors.New("empty hex quantity") }
 n:=new(big.Int)
 if _,ok:=n.SetString(raw,16);!ok || n.Sign()<0 { return "",errors.New("invalid hex quantity") }
 return n.String(),nil
}
func (a *app) saveLocked() error {
 b,e:=json.MarshalIndent(a.st,"","  ");if e!=nil{return e}
 dir:=filepath.Dir(a.path);if e=os.MkdirAll(dir,0700);e!=nil{return e}
 tmp:=a.path+".tmp";f,e:=os.OpenFile(tmp,os.O_CREATE|os.O_TRUNC|os.O_WRONLY,0600);if e!=nil{return e}
 if _,e=f.Write(b);e!=nil{_ = f.Close();return e}
 if e=f.Sync();e!=nil{_ = f.Close();return e}
 if e=f.Close();e!=nil{return e}
 if e=os.Rename(tmp,a.path);e!=nil{return e}
 d,e:=os.Open(dir);if e!=nil{return e};defer d.Close()
 return d.Sync()
}
func validateEventIdempotency(existing map[string]observation, incoming []observation) error {
 seen:=make(map[string]observation,len(incoming))
 for _,ev:=range incoming {
  if ev.ID=="" { return errors.New("empty event id") }
  if prior,ok:=seen[ev.ID];ok {
   a,_:=json.Marshal(prior);b,_:=json.Marshal(ev)
   if !bytes.Equal(a,b){return fmt.Errorf("conflicting duplicate event id %s in scan batch",ev.ID)}
   continue
  }
  seen[ev.ID]=ev
  if prior,ok:=existing[ev.ID];ok {
   a,_:=json.Marshal(prior);b,_:=json.Marshal(ev)
   if !bytes.Equal(a,b){return fmt.Errorf("event id %s already exists with different payload; reconciliation required",ev.ID)}
  }
 }
 return nil
}
func evmEventID(c chainConfig, txHash string, logIndex uint64) string {
	return fmt.Sprintf("%d:%s:%s:%d", c.ID, strings.ToLower(c.GenesisHash), strings.ToLower(txHash), logIndex)
}

func decorateObservations(c chainConfig, required uint64, events []observation) {
	for i := range events {
		events[i].NetworkGenesis = strings.ToLower(c.GenesisHash)
		events[i].RequiredConfirmations = required
		events[i].FinalityMode = "confirmation_count_only_not_consensus_finality"
		if events[i].Kind == "native" {
			events[i].AssetKey = c.Name + ":native"
		} else {
			events[i].AssetKey = c.Name + ":erc20:" + strings.ToLower(events[i].AssetContract)
		}
	}
}

func requireSavedCursorHash(chain string, cursor uint64, hash string) error {
	if cursor > 0 && hash == "" { return fmt.Errorf("%s saved cursor %d has no retained block hash; observer halted for manual reconciliation", chain, cursor) }
	return nil
}

func (a *app) scan(ctx context.Context,c chainConfig) error {
	var latestHex string; if e:=c.RPC.call(ctx,"eth_blockNumber",[]any{},&latestHex);e!=nil{return e}; latest,e:=hexUint(latestHex);if e!=nil{return e}
	if latest<a.minConf{return nil}; target:=latest-a.minConf+1
	a.mu.Lock(); cursor:=a.st.Cursors[c.ID]; a.mu.Unlock()
	// Verify the saved tip and locate a canonical ancestor within the retained
	// 128-block journal window. If no ancestor is found, stop rather than
	// silently keeping potentially orphaned deposit observations.
	if cursor>0 {
		a.mu.RLock()
		old:=a.st.Hashes[fmt.Sprintf("%d:%d",c.ID,cursor)]
		a.mu.RUnlock()
		if err:=requireSavedCursorHash(c.Name,cursor,old); err!=nil { return err }
		if old!="" {
			var tip struct{Hash string `json:"hash"`}
			tag:="0x"+strconv.FormatUint(cursor,16)
			if e=c.RPC.call(ctx,"eth_getBlockByNumber",[]any{tag,false},&tip);e!=nil{return fmt.Errorf("%s reorg check: %w",c.Name,e)}
			if tip.Hash=="" || !strings.EqualFold(tip.Hash,old) {
				floor:=uint64(0);if cursor>128{floor=cursor-128}
				ancestor:=uint64(0);found:=false
				for h:=cursor; ; h-- {
					a.mu.RLock();saved:=a.st.Hashes[fmt.Sprintf("%d:%d",c.ID,h)];a.mu.RUnlock()
					if saved!="" {
						var canonical struct{Hash string `json:"hash"`}
						blockTag:="0x"+strconv.FormatUint(h,16)
						if e=c.RPC.call(ctx,"eth_getBlockByNumber",[]any{blockTag,false},&canonical);e!=nil{return fmt.Errorf("%s ancestor lookup at %d: %w",c.Name,h,e)}
						if canonical.Hash!=""&&strings.EqualFold(canonical.Hash,saved){ancestor=h;found=true;break}
					}
					if h==floor{break}
				}
				if !found{return fmt.Errorf("%s reorg exceeds retained 128-block window; observer halted for manual reconciliation",c.Name)}
				a.mu.Lock()
				for id,ev:=range a.st.Events{if ev.ChainID==c.ID&&ev.BlockNumber>ancestor{delete(a.st.Events,id)}}
				for key:=range a.st.Hashes{var chainID int64;var h uint64;if _,scanErr:=fmt.Sscanf(key,"%d:%d",&chainID,&h);scanErr==nil&&chainID==c.ID&&h>ancestor{delete(a.st.Hashes,key)}}
				a.st.Cursors[c.ID]=ancestor
				if e=a.saveLocked();e!=nil{a.mu.Unlock();return e}
				cursor=ancestor
				a.mu.Unlock()
			}
		}
	}
	for n:=cursor+1;n<=target;n++ {
		tag:="0x"+strconv.FormatUint(n,16)
		var block struct { Hash string `json:"hash"`; Transactions []struct { Hash string `json:"hash"`; From string `json:"from"`; To *string `json:"to"`; Value string `json:"value"` } `json:"transactions"` }
		if e=c.RPC.call(ctx,"eth_getBlockByNumber",[]any{tag,true},&block);e!=nil{return e};if !validHash(block.Hash){return fmt.Errorf("%s block %d unavailable or has malformed hash",c.Name,n)}
		found:=[]observation{}
        blockTxIDs:=make(map[string]bool,len(block.Transactions))
        for _,tx:=range block.Transactions { if !validHash(tx.Hash) { return fmt.Errorf("%s block %d contains malformed transaction hash",c.Name,n) }; blockTxIDs[strings.ToLower(tx.Hash)]=true }
		for _,tx:=range block.Transactions { if tx.To!=nil&&strings.EqualFold(*tx.To,a.deposit) {
            if !validHash(tx.Hash)||!validAddress(tx.From)||!validAddress(*tx.To) { return fmt.Errorf("%s block %d contains a transaction with malformed hash or address",c.Name,n) }
			amount,amountErr:=parseHexAmount(tx.Value); if amountErr!=nil { return fmt.Errorf("%s block %d transaction %s has invalid value: %w",c.Name,n,tx.Hash,amountErr) }; if amount=="0" { continue }
			found=append(found,observation{ID:fmt.Sprintf("%d:%s:%s:0",c.ID,strings.ToLower(c.GenesisHash),strings.ToLower(tx.Hash)),Chain:c.Name,ChainID:c.ID,Kind:"native",TxHash:strings.ToLower(tx.Hash),BlockNumber:n,BlockHash:block.Hash,From:strings.ToLower(tx.From),To:a.deposit,AmountRaw:amount,Confirmations:latest-n+1,State:"observed_confirmed"})
		} }
		for contract:=range c.Tokens {
			var logs []struct { Address string `json:"address"`; Topics []string `json:"topics"`; Data string `json:"data"`; TransactionHash string `json:"transactionHash"`; BlockNumber string `json:"blockNumber"`; BlockHash string `json:"blockHash"`; LogIndex string `json:"logIndex"`; Removed bool `json:"removed"` }
			filter:=map[string]any{"fromBlock":tag,"toBlock":tag,"address":contract,"topics":[]any{transferTopic,nil,"0x000000000000000000000000"+strings.TrimPrefix(a.deposit,"0x")}}
			if e=c.RPC.call(ctx,"eth_getLogs",[]any{filter},&logs);e!=nil{return e}
			for _,lg:=range logs {if lg.Removed{continue};if len(lg.Topics)!=3||!strings.EqualFold(lg.Topics[0],transferTopic){return fmt.Errorf("%s block %d returned a malformed Transfer log",c.Name,n)};if !strings.EqualFold(lg.Address,contract)||!strings.EqualFold(lg.BlockHash,block.Hash)||!validHash(lg.BlockHash)||!validHash(lg.TransactionHash)||!blockTxIDs[strings.ToLower(lg.TransactionHash)]{return fmt.Errorf("%s block %d returned a log with mismatched or malformed transaction provenance",c.Name,n)};bn,blockErr:=hexUint(lg.BlockNumber);if blockErr!=nil||bn!=n{return fmt.Errorf("%s block %d returned a log with invalid block number",c.Name,n)};logIndex,idxErr:=hexUint(lg.LogIndex);if idxErr!=nil{return fmt.Errorf("%s block %d returned a log with invalid log index",c.Name,n)};from,to:=topicAddress(lg.Topics[1]),topicAddress(lg.Topics[2]);if from==""||to==""||!strings.EqualFold(to,a.deposit){return fmt.Errorf("%s block %d returned a log with invalid indexed addresses",c.Name,n)};amount,amountErr:=parseERC20Amount(lg.Data);if amountErr!=nil{return fmt.Errorf("%s block %d returned a log with invalid ERC-20 uint256 amount: %w",c.Name,n,amountErr)};found=append(found,observation{ID:evmEventID(c,lg.TransactionHash,logIndex),Chain:c.Name,ChainID:c.ID,Kind:"erc20",TxHash:strings.ToLower(lg.TransactionHash),LogIndex:strconv.FormatUint(logIndex,10),BlockNumber:bn,BlockHash:lg.BlockHash,From:from,To:to,AssetContract:contract,AmountRaw:amount,Confirmations:latest-n+1,State:"observed_confirmed"})}
		}
		decorateObservations(c,a.minConf,found);
		a.mu.Lock();if e=validateEventIdempotency(a.st.Events,found);e!=nil{a.mu.Unlock();return fmt.Errorf("%s block %d idempotency conflict: %w",c.Name,n,e)};a.st.Hashes[fmt.Sprintf("%d:%d",c.ID,n)]=block.Hash;for _,ev:=range found{a.st.Events[ev.ID]=ev};a.st.Cursors[c.ID]=n
		if len(a.st.Hashes)>256 {cut:=uint64(0);if n>128{cut=n-128};for key:=range a.st.Hashes{var chainID int64;var h uint64;if _,e:=fmt.Sscanf(key,"%d:%d",&chainID,&h);e==nil&&chainID==c.ID&&h<cut{delete(a.st.Hashes,key)}}}
		e=a.saveLocked();a.mu.Unlock();if e!=nil{return e}
	}
	return nil
}
func main(){
	deposit:=strings.ToLower(required("EVM_DEPOSIT_ADDRESS"));if !validAddress(deposit){log.Fatal("EVM_DEPOSIT_ADDRESS must be a valid 20-byte 0x address")}
	token:=required("OBSERVER_API_TOKEN");conf:=uint64(12);if v:=env("EVM_MIN_CONFIRMATIONS");v!=""{n,e:=strconv.ParseUint(v,10,64);if e!=nil||n<1{log.Fatal("EVM_MIN_CONFIRMATIONS must be positive")};conf=n}
	path:=env("EVM_JOURNAL_PATH");if path==""{path="/data/evm-events.json"}
	a:=&app{deposit:deposit,minConf:conf,path:path,token:token,st:state{Cursors:map[int64]uint64{},Hashes:map[string]string{},Events:map[string]observation{}}}
	if b,e:=os.ReadFile(path);e==nil{if e=json.Unmarshal(b,&a.st);e!=nil{log.Fatalf("invalid journal: %v",e)}};if a.st.Cursors==nil{a.st.Cursors=map[int64]uint64{}};if a.st.Hashes==nil{a.st.Hashes=map[string]string{}};if a.st.Events==nil{a.st.Events=map[string]observation{}}
	configs:=[]struct{name,id,url,tokens string}{{"ethereum", "1",required("ETH_RPC_URL"),env("ETH_TOKEN_CONTRACTS")},{"bnb", "56",required("BNB_RPC_URL"),env("BNB_TOKEN_CONTRACTS")}}
	for _,v:=range configs{id,_:=strconv.ParseInt(v.id,10,64);c:=chainConfig{Name:v.name,ID:id,RPC:rpcClient{url:v.url,http:&http.Client{Timeout:20*time.Second}},Tokens:parseTokens(v.tokens)}
		ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);var chainHex string;e:=c.RPC.call(ctx,"eth_chainId",[]any{},&chainHex);cancel();if e!=nil{log.Fatalf("%s RPC unavailable: %v",v.name,e)};got,e:=hexUint(chainHex);if e!=nil||got!=uint64(c.ID){log.Fatalf("%s chain ID mismatch: got %s expected %d",v.name,chainHex,c.ID)}
        genesisEnv:=strings.ToUpper(v.name)+"_GENESIS_HASH"
        expectedGenesis:=strings.ToLower(required(genesisEnv))
        if !validHash(expectedGenesis) { log.Fatalf("%s must be a 32-byte 0x-prefixed genesis hash",genesisEnv) }
        var genesis struct { Hash string `json:"hash"` }
        ctx,cancel=context.WithTimeout(context.Background(),15*time.Second)
        e=c.RPC.call(ctx,"eth_getBlockByNumber",[]any{"0x0",false},&genesis)
        cancel()
        if e!=nil { log.Fatalf("%s genesis lookup failed: %v",v.name,e) }
        if !strings.EqualFold(genesis.Hash,expectedGenesis) { log.Fatalf("%s genesis hash mismatch; refusing RPC endpoint",v.name) }
		c.GenesisHash=expectedGenesis
		if a.st.Cursors[c.ID]==0 { start:=env(strings.ToUpper(v.name)+"_START_BLOCK"); if start=="" { log.Fatalf("missing %s_START_BLOCK; set the first block to scan to avoid an accidental genesis scan",strings.ToUpper(v.name)) }; n,e:=strconv.ParseUint(start,10,64); if e!=nil||n<1 { log.Fatalf("invalid start block for %s",v.name) }; a.st.Cursors[c.ID]=n-1 }
		a.chains=append(a.chains,c)
	}
	mux:=http.NewServeMux();mux.HandleFunc("/healthz",func(w http.ResponseWriter,r *http.Request){write(w,200,map[string]any{"status":"ok","mode":"read_only_observer","chains":[]string{"ethereum","bnb"},"credit_created":false,"withdrawal_enabled":false})})
	protected:=http.NewServeMux();protected.HandleFunc("/bridge/evm/status",func(w http.ResponseWriter,r *http.Request){a.mu.RLock();defer a.mu.RUnlock();write(w,200,map[string]any{"deposit_address":a.deposit,"min_confirmations":a.minConf,"cursors":a.st.Cursors,"event_count":len(a.st.Events),"mode":"read_only","credit_created":false,"withdrawal_enabled":false})})
	protected.HandleFunc("/bridge/evm/events",func(w http.ResponseWriter,r *http.Request){if r.Method!="GET"{http.Error(w,"GET required",405);return};a.mu.RLock();defer a.mu.RUnlock();events:=make([]observation,0,len(a.st.Events));for _,ev:=range a.st.Events{events=append(events,ev)};write(w,200,map[string]any{"events":events,"credit_created":false,"withdrawal_enabled":false})})
	mux.Handle("/bridge/",auth(protected,token));mux.HandleFunc("/",func(w http.ResponseWriter,r *http.Request){http.NotFound(w,r)})
	go func(){for{for _,c:=range a.chains{ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);if e:=a.scan(ctx,c);e!=nil{log.Printf("%s scan: %v",c.Name,e)};cancel()};time.Sleep(5*time.Second)}}()
	port:=env("PORT");if port==""{port="8080"};log.Printf("read-only Ethereum/BNB observer listening on :%s",port);log.Fatal(http.ListenAndServe(":"+port,mux))
}
func write(w http.ResponseWriter,status int,v any){w.Header().Set("Content-Type","application/json");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(v)}
func auth(next http.Handler,token string)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){got:=strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer ");if got==""||subtle.ConstantTimeCompare([]byte(got),[]byte(token))!=1{http.Error(w,"unauthorized",401);return};next.ServeHTTP(w,r)})}
