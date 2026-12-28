package bitcoinrpc

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// CoreClient talks to a self-hosted Bitcoin Core wallet RPC. Unlike Client,
// it supports wallet-backed PSBT construction and signing; credentials are
// supplied separately and never embedded in the URL or logged.
type CoreClient struct {
	endpoint string
	username string
	password string
	wallet   string
	http     *http.Client
}

type coreEnvelope struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code int `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func NewCoreClient(endpoint, username, password, wallet string) (*CoreClient, error) {
	endpoint = strings.TrimSpace(endpoint)
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("Bitcoin Core RPC endpoint must be an HTTP(S) URL without embedded credentials, query, or fragment")
	}
	// Plain HTTP is permitted only over loopback or Railway's private service network.
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "http" && host != "localhost" && host != "127.0.0.1" && !strings.HasSuffix(host, ".railway.internal") {
		return nil, errors.New("Bitcoin Core RPC over HTTP is restricted to loopback or Railway private networking")
	}
	if strings.TrimSpace(username) == "" || password == "" || strings.TrimSpace(wallet) == "" {
		return nil, errors.New("Bitcoin Core RPC username, password, and wallet name are required")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/wallet/" + url.PathEscape(wallet)
	return &CoreClient{
		endpoint: u.String(), username: username, password: password, wallet: wallet,
		http: &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func (c *CoreClient) call(ctx context.Context, method string, params any, out any) error {
	body, err := json.Marshal(rpcRequest{JSONRPC: "1.0", ID: "btc-mainnet-withdrawal", Method: method, Params: params})
	if err != nil { return err }
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil { return err }
	req.SetBasicAuth(c.username, c.password)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil { return fmt.Errorf("Bitcoin Core RPC request failed: %w", err) }
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("Bitcoin Core RPC returned HTTP %d", resp.StatusCode)
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, 1<<20))
	dec.UseNumber()
	var envelope coreEnvelope
	if err := dec.Decode(&envelope); err != nil { return fmt.Errorf("invalid Bitcoin Core RPC response: %w", err) }
	if envelope.Error != nil { return fmt.Errorf("Bitcoin Core RPC error %d: %s", envelope.Error.Code, envelope.Error.Message) }
	if out == nil { return nil }
	if len(envelope.Result) == 0 || string(envelope.Result) == "null" { return errors.New("Bitcoin Core RPC returned an empty result") }
	resultDecoder := json.NewDecoder(bytes.NewReader(envelope.Result))
	resultDecoder.UseNumber()
	if err := resultDecoder.Decode(out); err != nil { return fmt.Errorf("invalid Bitcoin Core RPC result: %w", err) }
	return nil
}

type CoreWalletInfo struct {
	WalletName string `json:"walletname"`
	Format string `json:"format"`
	PrivateKeysEnabled bool `json:"private_keys_enabled"`
	UnlockedUntil int64 `json:"unlocked_until"`
}

type CoreMainnetInfo struct {
	Chain string `json:"chain"`
	Blocks int64 `json:"blocks"`
	Headers int64 `json:"headers"`
	InitialBlockDownload bool `json:"initialblockdownload"`
	Pruned bool `json:"pruned"`
}

func (c *CoreClient) BlockchainInfo(ctx context.Context) (CoreMainnetInfo, error) {
	// getblockchaininfo is a node-wide RPC, so call the base endpoint.
	var info CoreMainnetInfo
	err := c.callAtBase(ctx, "getblockchaininfo", []any{}, &info)
	return info, err
}

func (c *CoreClient) callAtBase(ctx context.Context, method string, params any, out any) error {
	u, err := url.Parse(c.endpoint)
	if err != nil { return err }
	u.Path = strings.TrimSuffix(u.Path, "/wallet/"+url.PathEscape(c.wallet))
	return c.callURL(ctx, u.String(), method, params, out)
}

func (c *CoreClient) callURL(ctx context.Context, endpoint, method string, params any, out any) error {
	body, err := json.Marshal(rpcRequest{JSONRPC: "1.0", ID: "btc-mainnet-withdrawal", Method: method, Params: params})
	if err != nil { return err }
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil { return err }
	req.SetBasicAuth(c.username, c.password)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil { return fmt.Errorf("Bitcoin Core RPC request failed: %w", err) }
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 { return fmt.Errorf("Bitcoin Core RPC returned HTTP %d", resp.StatusCode) }
	dec := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)); dec.UseNumber()
	var envelope coreEnvelope
	if err := dec.Decode(&envelope); err != nil { return err }
	if envelope.Error != nil { return fmt.Errorf("Bitcoin Core RPC error %d: %s", envelope.Error.Code, envelope.Error.Message) }
	if out == nil { return nil }
	resultDecoder := json.NewDecoder(bytes.NewReader(envelope.Result)); resultDecoder.UseNumber()
	return resultDecoder.Decode(out)
}

func (c *CoreClient) WalletInfo(ctx context.Context) (CoreWalletInfo, error) {
	var info CoreWalletInfo
	err := c.call(ctx, "getwalletinfo", []any{}, &info)
	return info, err
}

func btcNumberFromSats(sats int64) (json.Number, error) {
	if sats <= 0 { return "", errors.New("withdrawal amount must be positive") }
	whole, fraction := sats/100000000, sats%100000000
	return json.Number(strconv.FormatInt(whole, 10) + "." + fmt.Sprintf("%08d", fraction)), nil
}

func btcNumberToSats(value json.Number) (int64, error) {
	rat, ok := new(big.Rat).SetString(value.String())
	if !ok { return 0, errors.New("Bitcoin Core returned an invalid BTC amount") }
	rat.Mul(rat, big.NewRat(100000000, 1))
	if !rat.IsInt() || !rat.Num().IsInt64() { return 0, errors.New("Bitcoin Core returned a non-satoshi precision amount") }
	return rat.Num().Int64(), nil
}

type CoreOutpoint struct {
	TxID string `json:"txid"`
	Vout uint32 `json:"vout"`
}

type CoreWithdrawalResult struct {
	TxID string `json:"txid"`
	SignedRawTxHex string `json:"signed_raw_tx_hex,omitempty"`
	FeeSats int64 `json:"fee_sats"`
	PSBTCreated bool `json:"psbt_created"`
	Signed bool `json:"signed"`
	Finalized bool `json:"finalized"`
	Broadcast bool `json:"broadcast"`
	Blocks int64 `json:"blocks"`
}

// CreateSignBroadcast builds and signs a PSBT inside the configured Bitcoin
// Core wallet, enforces the caller's fee ceiling, finalizes it, then broadcasts
// directly to Bitcoin Mainnet. The caller must enforce ledger reservation,
// approval, idempotency, destination policy, and durable TXID persistence.
// ReleasePSBTInputs unlocks only the outpoints referenced by this PSBT.
// It deliberately never calls lockunspent with an omitted outpoint list.
func (c *CoreClient) ReleasePSBTInputs(ctx context.Context, psbt string) error {
	if strings.TrimSpace(psbt) == "" {
		return errors.New("PSBT is required to release its reserved inputs")
	}
	var decoded struct {
		Tx struct {
			Vin []struct {
				TxID string `json:"txid"`
				Vout uint32 `json:"vout"`
			} `json:"vin"`
		} `json:"tx"`
	}
	if err := c.call(ctx, "decodepsbt", []any{psbt}, &decoded); err != nil {
		return fmt.Errorf("cannot decode PSBT to release its exact inputs: %w", err)
	}
	if len(decoded.Tx.Vin) == 0 {
		return errors.New("PSBT contains no inputs; refusing broad UTXO unlock")
	}
	inputs := make([]map[string]any, 0, len(decoded.Tx.Vin))
	for _, in := range decoded.Tx.Vin {
		if len(in.TxID) != 64 {
			return errors.New("PSBT contains malformed input txid")
		}
		if _, err := hex.DecodeString(in.TxID); err != nil {
			return errors.New("PSBT contains non-hexadecimal input txid")
		}
		inputs = append(inputs, map[string]any{"txid": strings.ToLower(in.TxID), "vout": in.Vout})
	}
	var unlocked bool
	if err := c.call(ctx, "lockunspent", []any{true, inputs}, &unlocked); err != nil {
		return fmt.Errorf("Bitcoin Core could not release the PSBT input reservations: %w", err)
	}
	if !unlocked {
		return errors.New("Bitcoin Core did not confirm release of PSBT input reservations")
	}
	return nil
}

func (c *CoreClient) PrepareSigned(ctx context.Context, inputs []CoreOutpoint, destination, changeAddress string, amountSats, maxFeeSats int64, feeRateSatVByte int64) (CoreWithdrawalResult, error) {
	var result CoreWithdrawalResult
	destination = strings.TrimSpace(destination)
	if destination == "" || changeAddress == "" || len(inputs) == 0 || len(inputs) > 100 || amountSats <= 0 || maxFeeSats < 0 || feeRateSatVByte <= 0 {
		return result, errors.New("reserved inputs, destination, change address, positive amount and fee rate, and non-negative fee ceiling are required")
	}
	info, err := c.BlockchainInfo(ctx)
	if err != nil { return result, err }
	result.Blocks = info.Blocks
	if info.Chain != "main" || info.InitialBlockDownload {
		return result, fmt.Errorf("refusing Bitcoin Mainnet withdrawal: chain=%q initial_block_download=%t", info.Chain, info.InitialBlockDownload)
	}
	walletInfo, err := c.WalletInfo(ctx)
	if err != nil { return result, err }
	if !walletInfo.PrivateKeysEnabled { return result, errors.New("configured Bitcoin Core wallet is watch-only and cannot sign withdrawals") }
	seenInputs := make(map[string]struct{}, len(inputs))
	coreInputs := make([]map[string]any, 0, len(inputs))
	for _, input := range inputs {
		txid := strings.ToLower(strings.TrimSpace(input.TxID))
		if len(txid) != 64 { return result, errors.New("reserved input TXID must be 64 hexadecimal characters") }
		if _, err := hex.DecodeString(txid); err != nil { return result, errors.New("reserved input TXID must be hexadecimal") }
		key := txid + ":" + strconv.FormatUint(uint64(input.Vout), 10)
		if _, exists := seenInputs[key]; exists { return result, errors.New("duplicate reserved Bitcoin outpoint") }
		seenInputs[key] = struct{}{}
		coreInputs = append(coreInputs, map[string]any{"txid": txid, "vout": input.Vout})
	}
	amount, err := btcNumberFromSats(amountSats)
	if err != nil { return result, err }
	feeRateBTCPerKVByte := new(big.Rat).SetFrac(big.NewInt(feeRateSatVByte), big.NewInt(100000))
	feeRateText := feeRateBTCPerKVByte.FloatString(8)
	feeRate, _ := new(big.Rat).SetString(feeRateText)
	outputs := map[string]json.Number{destination: amount}
	options := map[string]any{"fee_rate": json.Number(feeRate.FloatString(8)), "replaceable": false, "lockUnspents": true, "add_inputs": false, "changeAddress": changeAddress}
	var created struct {
		PSBT string `json:"psbt"`
		Fee json.Number `json:"fee"`
	}
	if err := c.call(ctx, "walletcreatefundedpsbt", []any{coreInputs, outputs, 0, options, true}, &created); err != nil { return result, err }
	result.PSBTCreated = created.PSBT != ""
	if !result.PSBTCreated { return result, errors.New("Bitcoin Core did not create a PSBT") }
	result.FeeSats, err = btcNumberToSats(created.Fee)
	if err != nil { return result, err }
	if result.FeeSats > maxFeeSats {
		if releaseErr := c.ReleasePSBTInputs(ctx, created.PSBT); releaseErr != nil {
			return result, fmt.Errorf("fee ceiling exceeded (%d > %d sats); input reservations remain locked because safe release failed: %w", result.FeeSats, maxFeeSats, releaseErr)
		}
		return result, fmt.Errorf("Bitcoin Core fee %d sats exceeds approved ceiling %d sats", result.FeeSats, maxFeeSats)
	}
	var processed struct {
		PSBT string `json:"psbt"`
		Complete bool `json:"complete"`
	}
	if err := c.call(ctx, "walletprocesspsbt", []any{created.PSBT, true, "ALL", true}, &processed); err != nil { return result, err }
	result.Signed = processed.PSBT != ""
	if !result.Signed { return result, errors.New("Bitcoin Core wallet did not return a signed PSBT") }
	var finalized struct {
		Hex string `json:"hex"`
		Complete bool `json:"complete"`
	}
	if err := c.call(ctx, "finalizepsbt", []any{processed.PSBT, true}, &finalized); err != nil { return result, err }
	result.Finalized = finalized.Complete && finalized.Hex != ""
	if !result.Finalized { return result, errors.New("Bitcoin Core could not finalize all PSBT inputs") }
	var decoded struct { TxID string `json:"txid"` }
	if err := c.callAtBase(ctx, "decoderawtransaction", []any{finalized.Hex}, &decoded); err != nil {
		return result, fmt.Errorf("cannot derive TXID from finalized signed transaction: %w", err)
	}
	txid := strings.ToLower(strings.TrimSpace(decoded.TxID))
	if len(txid) != 64 { return result, errors.New("Bitcoin Core returned an invalid locally decoded transaction id") }
	if _, err := hex.DecodeString(txid); err != nil { return result, errors.New("Bitcoin Core returned a malformed locally decoded transaction id") }
	result.TxID = txid
	result.SignedRawTxHex = finalized.Hex
	// Deliberately do not broadcast here. The caller must durably persist
	// SignedRawTxHex and TxID before calling BroadcastPersisted.
	return result, nil
}

// BroadcastPersisted verifies the signed bytes and TXID, asks the caller to
// prove that the exact bytes/TXID pair is durably stored, and only then
// broadcasts. The verifier should read the committed execution row from
// PostgreSQL; a nil verifier is always rejected.
func (c *CoreClient) BroadcastPersisted(ctx context.Context, signedRawTxHex, expectedTxID string,
	verifyPersisted func(context.Context, string, string) error) (string, error) {
	signedRawTxHex = strings.TrimSpace(signedRawTxHex)
	expectedTxID = strings.ToLower(strings.TrimSpace(expectedTxID))
	if signedRawTxHex == "" || len(signedRawTxHex)%2 != 0 {
		return "", errors.New("persisted signed raw transaction must be non-empty even-length hexadecimal")
	}
	if _, err := hex.DecodeString(signedRawTxHex); err != nil { return "", errors.New("persisted signed raw transaction is not hexadecimal") }
	if len(expectedTxID) != 64 { return "", errors.New("persisted TXID must be 64 hexadecimal characters") }
	if _, err := hex.DecodeString(expectedTxID); err != nil { return "", errors.New("persisted TXID is not hexadecimal") }
	if verifyPersisted == nil { return "", errors.New("durable persistence verifier is required before broadcast") }
	var decoded struct { TxID string `json:"txid"` }
	if err := c.callAtBase(ctx, "decoderawtransaction", []any{signedRawTxHex}, &decoded); err != nil {
		return "", fmt.Errorf("cannot verify persisted signed transaction: %w", err)
	}
	if !strings.EqualFold(decoded.TxID, expectedTxID) {
		return "", errors.New("persisted TXID does not match the signed transaction bytes")
	}
	if err := verifyPersisted(ctx, signedRawTxHex, expectedTxID); err != nil {
		return "", fmt.Errorf("signed transaction is not durably persisted; refusing broadcast: %w", err)
	}
	var broadcastTxID string
	if err := c.call(ctx, "sendrawtransaction", []any{signedRawTxHex}, &broadcastTxID); err != nil {
		return "", err
	}
	if !strings.EqualFold(broadcastTxID, expectedTxID) {
		return "", errors.New("Bitcoin Core broadcast TXID differs from the durably persisted TXID")
	}
	return expectedTxID, nil
}

type CoreTransactionStatus struct {
	TxID string `json:"txid"`
	Confirmations int64 `json:"confirmations"`
	BlockHash string `json:"blockhash"`
	BlockHeight int64 `json:"blockheight"`
	Trusted bool `json:"trusted"`
}

func (c *CoreClient) TransactionStatus(ctx context.Context, txid string) (CoreTransactionStatus, error) {
	var status CoreTransactionStatus
	txid = strings.ToLower(strings.TrimSpace(txid))
	if len(txid) != 64 {
		return status, errors.New("transaction id must be 64 hexadecimal characters")
	}
	if _, err := hex.DecodeString(txid); err != nil {
		return status, errors.New("transaction id must be hexadecimal")
	}
	if err := c.call(ctx, "gettransaction", []any{txid, true, true}, &status); err != nil {
		return status, err
	}
	if status.TxID != "" && !strings.EqualFold(status.TxID, txid) {
		return status, errors.New("Bitcoin Core returned a different transaction id")
	}
	status.TxID = txid
	return status, nil
}
