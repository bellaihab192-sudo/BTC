package bitcoinrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxRawTransactionBytes = 400_000

// Client broadcasts already-signed Bitcoin Mainnet transactions through a
// QuickNode-compatible Bitcoin JSON-RPC endpoint. It never handles private keys.
type Client struct {
	endpoint string
	token    string
	http     *http.Client
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      string `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}
type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func New(endpoint string) (*Client, error) {
	return NewWithToken(endpoint, "")
}

func NewWithToken(endpoint, token string) (*Client, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return nil, errors.New("QuickNode Bitcoin RPC is not configured")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return nil, errors.New("QuickNode RPC endpoint must be a valid HTTPS URL without embedded credentials")
	}
	return &Client{endpoint: endpoint, token: token, http: &http.Client{Timeout: 15 * time.Second}}, nil
}

func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	body, err := json.Marshal(rpcRequest{JSONRPC: "1.0", ID: "btc-mainnet-gateway", Method: method, Params: params})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("x-token", c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("Bitcoin RPC request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Preserve a short provider diagnostic to distinguish auth, rate-limit and upstream faults.
		// Never echo the configured access token if a provider reflects it.
		providerBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		detail := strings.TrimSpace(string(providerBody))
		if c.token != "" {
			detail = strings.ReplaceAll(detail, c.token, "[REDACTED]")
		}
		if len(detail) > 512 {
			detail = detail[:512]
		}
		if detail != "" {
			return fmt.Errorf("Bitcoin RPC returned HTTP %d: %s", resp.StatusCode, detail)
		}
		return fmt.Errorf("Bitcoin RPC returned HTTP %d", resp.StatusCode)
	}
	limited := io.LimitReader(resp.Body, 1<<20)
	var envelope rpcResponse
	if err := json.NewDecoder(limited).Decode(&envelope); err != nil {
		return fmt.Errorf("invalid Bitcoin RPC response: %w", err)
	}
	if envelope.Error != nil {
		return fmt.Errorf("Bitcoin RPC error %d: %s", envelope.Error.Code, envelope.Error.Message)
	}
	if out == nil {
		return nil
	}
	if len(envelope.Result) == 0 || string(envelope.Result) == "null" {
		return errors.New("Bitcoin RPC returned an empty result")
	}
	if err := json.Unmarshal(envelope.Result, out); err != nil {
		return fmt.Errorf("invalid Bitcoin RPC result: %w", err)
	}
	return nil
}

type BlockchainInfo struct {
	Chain                string `json:"chain"`
	Blocks               int64  `json:"blocks"`
	Headers              int64  `json:"headers"`
	InitialBlockDownload bool   `json:"initialblockdownload"`
}

func (c *Client) BlockchainInfo(ctx context.Context) (BlockchainInfo, error) {
	var info BlockchainInfo
	if err := c.call(ctx, "getblockchaininfo", []any{}, &info); err != nil {
		return info, err
	}
	return info, nil
}

// BroadcastMainnet rejects non-mainnet endpoints and only accepts raw signed
// transactions. Key creation, signing, custody and coin conversion are out of scope.
func (c *Client) BroadcastMainnet(ctx context.Context, rawHex string) (string, BlockchainInfo, error) {
	var zero BlockchainInfo
	rawHex = strings.TrimSpace(rawHex)
	if rawHex == "" || len(rawHex)%2 != 0 || len(rawHex) > maxRawTransactionBytes*2 {
		return "", zero, errors.New("raw transaction must be even-length hex and no larger than 400 KB")
	}
	for _, ch := range rawHex {
		if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F') {
			return "", zero, errors.New("raw transaction contains non-hex characters")
		}
	}
	info, err := c.BlockchainInfo(ctx)
	if err != nil {
		return "", zero, err
	}
	if info.Chain != "main" {
		return "", info, fmt.Errorf("refusing broadcast: QuickNode reports chain %q, not Bitcoin Mainnet", info.Chain)
	}
	if info.InitialBlockDownload {
		return "", info, errors.New("refusing broadcast: QuickNode node is still in initial block download")
	}
	var txid string
	if err := c.call(ctx, "sendrawtransaction", []any{rawHex}, &txid); err != nil {
		return "", info, err
	}
	if len(txid) != 64 {
		return "", info, errors.New("Bitcoin node returned an invalid transaction id")
	}
	for _, ch := range txid {
		if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F') {
			return "", info, errors.New("Bitcoin node returned an invalid transaction id")
		}
	}
	return strings.ToLower(txid), info, nil
}
