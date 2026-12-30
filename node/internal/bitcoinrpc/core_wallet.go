package bitcoinrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type CoreWallet struct {
	baseURL *url.URL
	walletURL *url.URL
	username string
	password string
	http *http.Client
	nextID atomic.Uint64
}

type CoreWalletConfig struct {
	URL string
	Username string
	Password string
	Wallet string
}

func NewCoreWallet(cfg CoreWalletConfig) (*CoreWallet, error) {
	raw := strings.TrimSpace(cfg.URL)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("Bitcoin Core RPC URL must be HTTP(S) without embedded credentials")
	}
	host := strings.ToLower(u.Hostname())
	privateHost := host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".railway.internal")
	if u.Scheme != "https" && !privateHost {
		return nil, errors.New("Bitcoin Core RPC credentials require HTTPS or private Railway networking")
	}
	if cfg.Username == "" || cfg.Password == "" || strings.TrimSpace(cfg.Wallet) == "" {
		return nil, errors.New("Bitcoin Core RPC username, password, and wallet name are required")
	}
	walletURL := *u
	walletURL.Path = strings.TrimRight(walletURL.Path, "/") + "/wallet/" + url.PathEscape(cfg.Wallet)
	return &CoreWallet{baseURL:u, walletURL:&walletURL, username:cfg.Username, password:cfg.Password, http:&http.Client{Timeout:30*time.Second}}, nil
}

type coreRPCEnvelope struct {
	Result json.RawMessage `json:"result"`
	Error *struct { Code int `json:"code"`; Message string `json:"message"` } `json:"error"`
}

func (c *CoreWallet) call(ctx context.Context, wallet bool, method string, params any, out any) error {
	body, err := json.Marshal(map[string]any{"jsonrpc":"1.0","id":c.nextID.Add(1),"method":method,"params":params})
	if err != nil { return err }
	endpoint := c.baseURL
	if wallet { endpoint = c.walletURL }
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil { return err }
	req.Header.Set("Content-Type","application/json")
	req.SetBasicAuth(c.username,c.password)
	resp, err := c.http.Do(req)
	if err != nil { return fmt.Errorf("Bitcoin Core RPC request failed: %w",err) }
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b,_:=io.ReadAll(io.LimitReader(resp.Body,1024))
		return fmt.Errorf("Bitcoin Core RPC HTTP %d: %s",resp.StatusCode,strings.TrimSpace(string(b)))
	}
	var envelope coreRPCEnvelope
	if err:=json.NewDecoder(io.LimitReader(resp.Body,2<<20)).Decode(&envelope); err!=nil { return fmt.Errorf("invalid Bitcoin Core RPC response: %w",err) }
	if envelope.Error!=nil { return fmt.Errorf("Bitcoin Core RPC %s failed (%d): %s",method,envelope.Error.Code,envelope.Error.Message) }
	if out!=nil {
		if len(envelope.Result)==0 || string(envelope.Result)=="null" { return errors.New("Bitcoin Core RPC returned an empty result") }
		if err:=json.Unmarshal(envelope.Result,out); err!=nil { return fmt.Errorf("invalid Bitcoin Core %s result: %w",method,err) }
	}
	return nil
}

type ReservedInput struct { TxID string `json:"txid"`; Vout uint32 `json:"vout"` }
type MainnetSignRequest struct {
	Network string `json:"network"`
	Destination string `json:"destination"`
	AmountSats int64 `json:"amount_sats"`
	MaxFeeSats int64 `json:"max_fee_sats"`
	FeeRateSatVByte int64 `json:"fee_rate_sat_vbyte"`
	ChangeAddress string `json:"change_address"`
	ReservedInputs []ReservedInput `json:"reserved_inputs"`
}
type MainnetSignedResult struct {
	Network string `json:"network"`
	Signed bool `json:"signed"`
	Broadcast bool `json:"broadcast"`
	TxID string `json:"txid"`
	RawTxHex string `json:"raw_tx_hex"`
	FeeSats string `json:"fee_sats"`
	ReservedInputs []ReservedInput `json:"reserved_inputs"`
}
type blockchainInfo struct { Chain string `json:"chain"`; InitialBlockDownload bool `json:"initialblockdownload"` }
type walletInfo struct { WalletName string `json:"walletname"`; UnlockedUntil *int64 `json:"unlocked_until"` }
type fundedPSBT struct { PSBT string `json:"psbt"`; Fee json.Number `json:"fee"` }
type processedPSBT struct { PSBT string `json:"psbt"` }
type finalizedPSBT struct { Complete bool `json:"complete"`; Hex string `json:"hex"`; Error string `json:"error"` }
type decodedTx struct {
	TxID string `json:"txid"`
	Vin []struct { TxID string `json:"txid"`; Vout uint32 `json:"vout"` } `json:"vin"`
	Vout []struct { Value json.Number `json:"value"`; ScriptPubKey struct { Address string `json:"address"`; Addresses []string `json:"addresses"` } `json:"scriptPubKey"` } `json:"vout"`
}

func btcToSats(value json.Number) (int64,error) {
	s:=value.String()
	parts:=strings.Split(s,".")
	if len(parts)>2 { return 0,errors.New("invalid BTC decimal") }
	whole,err:=strconv.ParseInt(parts[0],10,64); if err!=nil || whole<0 { return 0,errors.New("invalid BTC whole amount") }
	fraction:=""; if len(parts)==2 { fraction=parts[1] }
	if len(fraction)>8 { return 0,errors.New("BTC amount has more than eight decimal places") }
	fraction+=strings.Repeat("0",8-len(fraction))
	var frac int64
	if fraction!="" { frac,err=strconv.ParseInt(fraction,10,64); if err!=nil { return 0,err } }
	if whole > math.MaxInt64/100_000_000 { return 0,errors.New("BTC amount overflow") }
	return whole*100_000_000+frac,nil
}
func satsToBTC(sats int64) string {
	return fmt.Sprintf("%d.%08d",sats/100_000_000,sats%100_000_000)
}
func validTxID(s string) bool {
	if len(s)!=64 { return false }; for _,r:=range s { if !(r>='0'&&r<='9'||r>='a'&&r<='f'||r>='A'&&r<='F') { return false } }; return true
}

// SignMainnetPSBT creates, signs and finalizes a PSBT with the dedicated Bitcoin
// Core reserve wallet. It only returns signed bytes; broadcasting is a separate API.
func (c *CoreWallet) SignMainnetPSBT(ctx context.Context, req MainnetSignRequest) (MainnetSignedResult,error) {
	var result MainnetSignedResult
	if req.Network!="bitcoin-mainnet" { return result,errors.New("signer accepts Bitcoin Mainnet only") }
	if req.AmountSats<=0 || req.MaxFeeSats<=0 || req.FeeRateSatVByte<=0 || req.FeeRateSatVByte>100000 { return result,errors.New("invalid amount, fee ceiling, or fee rate") }
	if req.Destination=="" || req.ChangeAddress=="" || len(req.ReservedInputs)==0 || len(req.ReservedInputs)>100 { return result,errors.New("destination, change address, and 1..100 reserved inputs are required") }
	seen:=map[string]bool{}
	inputs:=make([]map[string]any,0,len(req.ReservedInputs))
	for _,in:=range req.ReservedInputs {
		if !validTxID(in.TxID) { return result,errors.New("invalid reserved outpoint txid") }
		key:=strings.ToLower(in.TxID)+":"+strconv.FormatUint(uint64(in.Vout),10)
		if seen[key] { return result,errors.New("duplicate reserved outpoint") }; seen[key]=true
		inputs=append(inputs,map[string]any{"txid":strings.ToLower(in.TxID),"vout":in.Vout,"sequence":uint32(0xfffffffd)})
	}
	var chain blockchainInfo
	if err:=c.call(ctx,false,"getblockchaininfo",[]any{},&chain); err!=nil { return result,err }
	if chain.Chain!="main" || chain.InitialBlockDownload { return result,errors.New("Bitcoin Core is not synchronized on Bitcoin Mainnet") }
	var wallet walletInfo
	if err:=c.call(ctx,true,"getwalletinfo",[]any{},&wallet); err!=nil { return result,err }
	if wallet.WalletName=="" { return result,errors.New("configured Bitcoin Core reserve wallet is unavailable") }
	if wallet.UnlockedUntil!=nil && *wallet.UnlockedUntil<=0 { return result,errors.New("Bitcoin Core reserve wallet is locked") }
	feeRateSatPerVByte:=float64(req.FeeRateSatVByte)
	opts:=map[string]any{"add_inputs":false,"changeAddress":req.ChangeAddress,"fee_rate":feeRateSatPerVByte,"lockUnspents":false,"replaceable":true}
	var funded fundedPSBT
	if err:=c.call(ctx,true,"walletcreatefundedpsbt",[]any{inputs,[]any{map[string]string{req.Destination:satsToBTC(req.AmountSats)}},0,opts,true},&funded); err!=nil { return result,err }
	if funded.PSBT=="" { return result,errors.New("Bitcoin Core did not create a PSBT") }
	feeSats,err:=btcToSats(funded.Fee); if err!=nil { return result,err }
	if feeSats<0 || feeSats>req.MaxFeeSats { return result,errors.New("Bitcoin Core PSBT fee exceeds approved maximum") }
	var processed processedPSBT
	if err:=c.call(ctx,true,"walletprocesspsbt",[]any{funded.PSBT,true,"ALL",true},&processed); err!=nil { return result,err }
	if processed.PSBT=="" { return result,errors.New("Bitcoin Core did not sign the PSBT") }
	var finalized finalizedPSBT
	if err:=c.call(ctx,true,"finalizepsbt",[]any{processed.PSBT,true},&finalized); err!=nil { return result,err }
	if !finalized.Complete || finalized.Hex=="" { return result,errors.New("Bitcoin Core could not finalize the PSBT: "+finalized.Error) }
	var decoded decodedTx
	if err:=c.call(ctx,false,"decoderawtransaction",[]any{finalized.Hex,true},&decoded); err!=nil { return result,err }
	if !validTxID(decoded.TxID) || len(decoded.Vin)!=len(req.ReservedInputs) { return result,errors.New("finalized transaction does not match reserved input count") }
	actual:=map[string]bool{}
	for _,in:=range decoded.Vin { actual[strings.ToLower(in.TxID)+":"+strconv.FormatUint(uint64(in.Vout),10)]=true }
	for key:=range seen { if !actual[key] { return result,errors.New("finalized transaction spends an unreserved input") } }
	var destinationTotal int64; destinationOutputs:=0
	for _,out:=range decoded.Vout {
		value,err:=btcToSats(out.Value); if err!=nil { return result,err }
		address:=out.ScriptPubKey.Address
		if address=="" && len(out.ScriptPubKey.Addresses)==1 { address=out.ScriptPubKey.Addresses[0] }
		if address==req.Destination { destinationOutputs++; destinationTotal+=value
		} else if address!=req.ChangeAddress { return result,errors.New("finalized transaction contains an unapproved output") }
	}
	if destinationOutputs!=1 || destinationTotal!=req.AmountSats { return result,errors.New("finalized transaction does not pay the exact approved destination amount") }
	return MainnetSignedResult{Network:"bitcoin-mainnet",Signed:true,Broadcast:false,TxID:strings.ToLower(decoded.TxID),RawTxHex:strings.ToLower(finalized.Hex),FeeSats:strconv.FormatInt(feeSats,10),ReservedInputs:req.ReservedInputs},nil
}



// BroadcastMainnetRawTransaction validates and directly submits a fully signed
// raw transaction to the external Bitcoin Mainnet mempool. It deliberately
// does not sign, select inputs, or mutate the withdrawal ledger; those actions
// remain the responsibility of the approved withdrawal worker.
func (c *CoreWallet) BroadcastMainnetRawTransaction(ctx context.Context, rawTxHex, expectedTxID string, maxFeeRateBTCPerKVByte float64) (string, error) {
	rawTxHex = strings.TrimSpace(rawTxHex)
	if rawTxHex == "" || len(rawTxHex) > 800000 || len(rawTxHex)%2 != 0 {
		return "", errors.New("raw transaction hex is empty, oversized, or malformed")
	}
	if _, err := hex.DecodeString(rawTxHex); err != nil {
		return "", errors.New("raw transaction is not valid hexadecimal")
	}
	if !validTxID(expectedTxID) {
		return "", errors.New("expected transaction ID is invalid")
	}
	if math.IsNaN(maxFeeRateBTCPerKVByte) || math.IsInf(maxFeeRateBTCPerKVByte, 0) || maxFeeRateBTCPerKVByte <= 0 || maxFeeRateBTCPerKVByte > 10 {
		return "", errors.New("approved maximum fee rate must be between 0 and 10 BTC/kvB")
	}

	var chain blockchainInfo
	if err := c.call(ctx, false, "getblockchaininfo", []any{}, &chain); err != nil {
		return "", err
	}
	if chain.Chain != "main" || chain.InitialBlockDownload {
		return "", errors.New("Bitcoin Core is not synchronized on Bitcoin Mainnet")
	}

	var decoded decodedTx
	if err := c.call(ctx, false, "decoderawtransaction", []any{rawTxHex, true}, &decoded); err != nil {
		return "", err
	}
	if !validTxID(decoded.TxID) || !strings.EqualFold(decoded.TxID, expectedTxID) {
		return "", errors.New("raw transaction ID does not match the approved transaction ID")
	}

	var checks []struct {
		TxID        string `json:"txid"`
		Allowed     bool   `json:"allowed"`
		RejectReason string `json:"reject-reason"`
	}
	if err := c.call(ctx, false, "testmempoolaccept", []any{[]string{rawTxHex}, maxFeeRateBTCPerKVByte}, &checks); err != nil {
		return "", err
	}
	if len(checks) != 1 || !strings.EqualFold(checks[0].TxID, expectedTxID) {
		return "", errors.New("Bitcoin Core mempool preflight returned an unexpected transaction")
	}
	if !checks[0].Allowed {
		reason := strings.TrimSpace(checks[0].RejectReason)
		if reason == "" {
			reason = "Bitcoin Core rejected the transaction"
		}
		return "", fmt.Errorf("Bitcoin Mainnet mempool preflight rejected transaction: %s", reason)
	}

	var broadcastTxID string
	if err := c.call(ctx, false, "sendrawtransaction", []any{rawTxHex, maxFeeRateBTCPerKVByte}, &broadcastTxID); err != nil {
		return "", err
	}
	if !validTxID(broadcastTxID) || !strings.EqualFold(broadcastTxID, expectedTxID) {
		return "", errors.New("Bitcoin Core broadcast returned a transaction ID mismatch")
	}
	return strings.ToLower(broadcastTxID), nil
}
