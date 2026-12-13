package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

type bitcoinMainnetInfo struct {
	Chain               string `json:"chain"`
	Blocks              int64  `json:"blocks"`
	Headers             int64  `json:"headers"`
	InitialBlockDownload bool  `json:"initialblockdownload"`
	BestBlockHash       string `json:"bestblockhash"`
}

// verifyMainnet checks both the RPC chain label and Bitcoin's immutable genesis
// block before any Bitcoin Mainnet operation is permitted.
func (r rpcClient) verifyMainnet(ctx context.Context) (bitcoinMainnetInfo, string, error) {
	var info bitcoinMainnetInfo
	if err := r.call(ctx, "getblockchaininfo", []any{}, &info); err != nil {
		return info, "", fmt.Errorf("getblockchaininfo: %w", err)
	}
	var genesis string
	if err := r.call(ctx, "getblockhash", []any{0}, &genesis); err != nil {
		return info, "", fmt.Errorf("getblockhash(0): %w", err)
	}
	if info.Chain != "main" || genesis != bitcoinMainnetGenesis {
		return info, genesis, errors.New("Bitcoin network identity mismatch; refusing non-Mainnet operation")
	}
	if info.InitialBlockDownload {
		return info, genesis, errors.New("Bitcoin Core is still in initial block download")
	}
	return info, genesis, nil
}

// broadcastMainnet accepts only a fully signed raw transaction and never
// reaches sendrawtransaction unless the RPC endpoint is proven to be Mainnet.
func (r rpcClient) broadcastMainnet(ctx context.Context, rawTxHex string) (string, error) {
	if len(rawTxHex) < 2 || len(rawTxHex) > 800000 || len(rawTxHex)%2 != 0 {
		return "", errors.New("raw transaction must be 1..400000 bytes of hexadecimal data")
	}
	if _, err := hex.DecodeString(rawTxHex); err != nil {
		return "", errors.New("raw transaction is not valid hexadecimal data")
	}
	if _, _, err := r.verifyMainnet(ctx); err != nil {
		return "", err
	}
	var txid string
	if err := r.call(ctx, "sendrawtransaction", []any{strings.ToLower(rawTxHex)}, &txid); err != nil {
		return "", fmt.Errorf("sendrawtransaction: %w", err)
	}
	if len(txid) != 64 {
		return "", errors.New("Bitcoin Core returned an invalid transaction id")
	}
	if _, err := hex.DecodeString(txid); err != nil {
		return "", errors.New("Bitcoin Core returned a non-hexadecimal transaction id")
	}
	return strings.ToLower(txid), nil
}
