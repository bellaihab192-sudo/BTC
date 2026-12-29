package bitcoinrpc

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// CoreOutpoint is an exact reserve UTXO selected and locked by the platform
// ledger. The adapter must never silently add wallet inputs.
type CoreOutpoint struct {
	TxID string `json:"txid"`
	Vout uint32 `json:"vout"`
}

// CoreSignedWithdrawal is returned to the custody worker. The worker must
// persist RawTxHex and TxID atomically in PostgreSQL before calling BroadcastRaw.
type CoreSignedWithdrawal struct {
	TxID string
	RawTxHex string
	FeeSats int64
	ReservedInputs []CoreOutpoint
}

// CreateSignReservedPSBT signs a transaction using only the exact outpoints
// reserved by the database. It deliberately does not broadcast.
func (c *CoreClient) CreateSignReservedPSBT(
	ctx context.Context,
	destination string,
	amountSats, maxFeeSats, feeRateSatVByte int64,
	reserved []CoreOutpoint,
) (CoreSignedWithdrawal, error) {
	var result CoreSignedWithdrawal
	destination = strings.TrimSpace(destination)
	if destination == "" || amountSats <= 0 || maxFeeSats < 0 || feeRateSatVByte <= 0 || len(reserved) == 0 {
		return result, errors.New("destination, positive amount and fee rate, fee ceiling, and reserved inputs are required")
	}

	info, err := c.BlockchainInfo(ctx)
	if err != nil { return result, err }
	if info.Chain != "main" || info.InitialBlockDownload {
		return result, fmt.Errorf("refusing Bitcoin withdrawal: chain=%q initial_block_download=%t", info.Chain, info.InitialBlockDownload)
	}
	walletInfo, err := c.WalletInfo(ctx)
	if err != nil { return result, err }
	if !walletInfo.PrivateKeysEnabled {
		return result, errors.New("configured Bitcoin Core wallet is watch-only and cannot sign withdrawals")
	}

	seen := make(map[string]struct{}, len(reserved))
	inputs := make([]map[string]any, 0, len(reserved))
	expected := make([]CoreOutpoint, 0, len(reserved))
	for _, in := range reserved {
		txid := strings.ToLower(strings.TrimSpace(in.TxID))
		if len(txid) != 64 {
			return result, errors.New("reserved outpoint has malformed txid")
		}
		if _, err := hex.DecodeString(txid); err != nil {
			return result, errors.New("reserved outpoint txid is not hexadecimal")
		}
		key := fmt.Sprintf("%s:%d", txid, in.Vout)
		if _, ok := seen[key]; ok {
			return result, errors.New("duplicate reserved outpoint")
		}
		seen[key] = struct{}{}
		inputs = append(inputs, map[string]any{"txid": txid, "vout": in.Vout})
		expected = append(expected, CoreOutpoint{TxID: txid, Vout: in.Vout})
	}
	sort.Slice(expected, func(i,j int) bool {
		if expected[i].TxID == expected[j].TxID { return expected[i].Vout < expected[j].Vout }
		return expected[i].TxID < expected[j].TxID
	})

	feeRate := new(big.Rat).SetFrac(big.NewInt(feeRateSatVByte), big.NewInt(100000))
	options := map[string]any{
		"fee_rate": json.Number(feeRate.FloatString(8)),
		"replaceable": false,
		"lockUnspents": true,
		"add_inputs": false,
	}
	amount, err := btcNumberFromSats(amountSats)
	if err != nil { return result, err }
	var created struct {
		PSBT string `json:"psbt"`
		Fee json.Number `json:"fee"`
	}
	if err := c.call(ctx, "walletcreatefundedpsbt", []any{inputs, map[string]json.Number{destination: amount}, 0, options, true}, &created); err != nil {
		return result, err
	}
	if created.PSBT == "" { return result, errors.New("Bitcoin Core returned an empty reserved-input PSBT") }
	result.FeeSats, err = btcNumberToSats(created.Fee)
	if err != nil {
		_ = c.ReleasePSBTInputs(ctx, created.PSBT)
		return CoreSignedWithdrawal{}, err
	}
	if result.FeeSats > maxFeeSats {
		if releaseErr := c.ReleasePSBTInputs(ctx, created.PSBT); releaseErr != nil {
			return CoreSignedWithdrawal{}, fmt.Errorf("fee ceiling exceeded and exact PSBT inputs could not be unlocked: %w", releaseErr)
		}
		return CoreSignedWithdrawal{}, fmt.Errorf("Bitcoin Core fee %d sats exceeds approved ceiling %d sats", result.FeeSats, maxFeeSats)
	}

	// Verify the wallet did not substitute or append any input.
	var decoded struct {
		Tx struct {
			Vin []struct {
				TxID string `json:"txid"`
				Vout uint32 `json:"vout"`
			} `json:"vin"`
		} `json:"tx"`
	}
	if err := c.call(ctx, "decodepsbt", []any{created.PSBT}, &decoded); err != nil {
		return CoreSignedWithdrawal{}, fmt.Errorf("cannot verify PSBT inputs against reserved UTXOs: %w", err)
	}
	actual := make([]CoreOutpoint, 0, len(decoded.Tx.Vin))
	for _, in := range decoded.Tx.Vin {
		actual = append(actual, CoreOutpoint{TxID: strings.ToLower(in.TxID), Vout: in.Vout})
	}
	sort.Slice(actual, func(i,j int) bool {
		if actual[i].TxID == actual[j].TxID { return actual[i].Vout < actual[j].Vout }
		return actual[i].TxID < actual[j].TxID
	})
	if len(actual) != len(expected) {
		return CoreSignedWithdrawal{}, errors.New("PSBT input count differs from database-reserved UTXOs; inputs remain locked for reconciliation")
	}
	for i := range expected {
		if actual[i] != expected[i] {
			return CoreSignedWithdrawal{}, errors.New("PSBT inputs differ from database-reserved UTXOs; inputs remain locked for reconciliation")
		}
	}

	var processed struct {
		PSBT string `json:"psbt"`
		Complete bool `json:"complete"`
	}
	if err := c.call(ctx, "walletprocesspsbt", []any{created.PSBT, true, "ALL", true}, &processed); err != nil {
		return CoreSignedWithdrawal{}, err
	}
	if processed.PSBT == "" || !processed.Complete {
		return CoreSignedWithdrawal{}, errors.New("Bitcoin Core did not completely sign the reserved-input PSBT")
	}
	var finalized struct {
		Hex string `json:"hex"`
		Complete bool `json:"complete"`
	}
	if err := c.call(ctx, "finalizepsbt", []any{processed.PSBT, true}, &finalized); err != nil {
		return CoreSignedWithdrawal{}, err
	}
	if !finalized.Complete || finalized.Hex == "" {
		return CoreSignedWithdrawal{}, errors.New("Bitcoin Core could not finalize the signed PSBT")
	}

	// decoderawtransaction computes the txid from the exact finalized bytes.
	var decodedTx struct { TxID string `json:"txid"` }
	if err := c.call(ctx, "decoderawtransaction", []any{finalized.Hex, true}, &decodedTx); err != nil {
		return CoreSignedWithdrawal{}, fmt.Errorf("cannot derive txid from finalized transaction: %w", err)
	}
	txid := strings.ToLower(decodedTx.TxID)
	if len(txid) != 64 {
		return CoreSignedWithdrawal{}, errors.New("Bitcoin Core returned an invalid locally decoded txid")
	}
	if _, err := hex.DecodeString(txid); err != nil {
		return CoreSignedWithdrawal{}, errors.New("Bitcoin Core returned a malformed locally decoded txid")
	}
	result.TxID = txid
	result.RawTxHex = finalized.Hex
	result.ReservedInputs = expected
	return result, nil
}

// BroadcastRaw may be called only after the caller has durably persisted the
// exact RawTxHex and TxID returned by CreateSignReservedPSBT.
func (c *CoreClient) BroadcastRaw(ctx context.Context, rawTxHex, expectedTxID string) (string, error) {
	rawTxHex = strings.TrimSpace(rawTxHex)
	expectedTxID = strings.ToLower(strings.TrimSpace(expectedTxID))
	if rawTxHex == "" || len(rawTxHex)%2 != 0 || expectedTxID == "" {
		return "", errors.New("persisted raw transaction and expected txid are required")
	}
	if _, err := hex.DecodeString(rawTxHex); err != nil { return "", errors.New("raw transaction must be hexadecimal") }
	var decoded struct { TxID string `json:"txid"` }
	if err := c.call(ctx, "decoderawtransaction", []any{rawTxHex, true}, &decoded); err != nil { return "", err }
	if !strings.EqualFold(decoded.TxID, expectedTxID) {
		return "", errors.New("persisted expected txid does not match raw transaction")
	}
	var rpcTxID string
	if err := c.callAtBase(ctx, "sendrawtransaction", []any{rawTxHex}, &rpcTxID); err != nil { return "", err }
	if !strings.EqualFold(rpcTxID, expectedTxID) {
		return "", errors.New("Bitcoin Core broadcast returned a different txid")
	}
	return strings.ToLower(rpcTxID), nil
}
