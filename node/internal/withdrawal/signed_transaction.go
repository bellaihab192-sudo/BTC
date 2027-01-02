package withdrawal

import (
	"errors"
	"math"
	"strconv"

	"bitcoin-core-v3/internal/core"
)

// ValidateSignedTransaction binds a locally signed native-chain transaction to
// the exact withdrawal destination and amount. The caller must still obtain
// the request and fee ceiling from the authoritative exchange ledger; values
// supplied by an untrusted browser are not authoritative.
func ValidateSignedTransaction(chain *core.Chain, tx core.Transaction, request Request, maxFeeBaseUnits string) error {
	if chain == nil {
		return errors.New("canonical chain is unavailable")
	}
	request = NormalizeRequest(request)
	if err := Validate(request); err != nil {
		return err
	}
	if request.NetworkID != "btc-native-v31" {
		return errors.New("signed transaction adapter only supports BTC Native V31")
	}
	amount, err := strconv.ParseInt(request.AmountBaseUnits, 10, 64)
	if err != nil || amount <= 0 {
		return errors.New("withdrawal amount is outside supported base-unit range")
	}
	maxFee, err := strconv.ParseInt(maxFeeBaseUnits, 10, 64)
	if err != nil || maxFee < 0 {
		return errors.New("invalid authoritative withdrawal fee ceiling")
	}
	if tx.LiquidityAction != "" || tx.PoolID != "" || tx.AMMAction != "" ||
		tx.AMMPoolID != "" || tx.AMMAsset0 != "" || tx.AMMAsset1 != "" ||
		tx.AMMFeeBPS != 0 || tx.AMMFeeAsset != "" {
		return errors.New("withdrawal transaction cannot contain liquidity or AMM actions")
	}
	if err := chain.ValidateTransaction(tx); err != nil {
		return err
	}

	var inputTotal int64
	owner := ""
	for _, input := range tx.Inputs {
		utxo, ok := chain.UTXOs[core.Key(input.Previous)]
		if !ok {
			return errors.New("withdrawal input is not in canonical UTXO state")
		}
		if utxo.Output.OutputAssetID() != core.AssetID || utxo.Output.PoolID != "" ||
			utxo.Output.AMMReservePoolID != "" || utxo.Output.LPTokenPoolID != "" {
			return errors.New("withdrawal inputs must be ordinary native BTC UTXOs")
		}
		if owner == "" {
			owner = utxo.Output.Address
		} else if owner != utxo.Output.Address {
			return errors.New("withdrawal inputs must have one wallet owner")
		}
		if utxo.Output.Value <= 0 || inputTotal > math.MaxInt64-utxo.Output.Value {
			return errors.New("withdrawal input total overflow")
		}
		inputTotal += utxo.Output.Value
	}
	if owner == "" || owner == request.Address {
		return errors.New("withdrawal sender and destination must be distinct")
	}

	var outputTotal int64
	var recipientOutputs, changeOutputs int
	for _, output := range tx.Outputs {
		if output.Value <= 0 || output.OutputAssetID() != core.AssetID ||
			output.PoolID != "" || output.AMMReservePoolID != "" || output.LPTokenPoolID != "" {
			return errors.New("withdrawal outputs must be ordinary native BTC outputs")
		}
		if outputTotal > math.MaxInt64-output.Value {
			return errors.New("withdrawal output total overflow")
		}
		outputTotal += output.Value
		switch output.Address {
		case request.Address:
			recipientOutputs++
			if output.Value != amount {
				return errors.New("signed transaction recipient amount does not match withdrawal request")
			}
		case owner:
			changeOutputs++
			if changeOutputs > 1 {
				return errors.New("withdrawal transaction has multiple change outputs")
			}
		default:
			return errors.New("signed transaction contains an unapproved third-party output")
		}
	}
	if recipientOutputs != 1 {
		return errors.New("signed transaction must contain exactly one withdrawal recipient output")
	}
	if outputTotal > inputTotal {
		return errors.New("withdrawal outputs exceed canonical input value")
	}
	fee := inputTotal - outputTotal
	if fee > maxFee {
		return errors.New("signed transaction fee exceeds authoritative withdrawal fee ceiling")
	}
	return nil
}
