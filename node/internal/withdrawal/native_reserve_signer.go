package withdrawal

import (
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"

	"bitcoin-core-v3/internal/core"
)

type NativeReserveInput struct {
	TxID  string `json:"txid"`
	Index uint32 `json:"index"`
}

type NativeReserveSignRequest struct {
	NetworkID       string               `json:"network_id"`
	ChainID         string               `json:"chain_id"`
	ReserveAddress  string               `json:"reserve_address"`
	Destination     string               `json:"destination_address"`
	AmountSatoshis  int64                `json:"amount_satoshis"`
	FeeSatoshis     int64                `json:"fee_satoshis"`
	Inputs          []NativeReserveInput `json:"inputs"`
}

type NativeReserveSignResult struct {
	NetworkID      string          `json:"network_id"`
	ChainID        string          `json:"chain_id"`
	Signed         bool            `json:"signed"`
	Broadcast      bool            `json:"broadcast"`
	Transaction    core.Transaction `json:"transaction"`
	TxID           string          `json:"txid"`
	InputSatoshis  int64           `json:"input_satoshis"`
	ChangeSatoshis int64           `json:"change_satoshis"`
	FeeSatoshis    int64           `json:"fee_satoshis"`
	Height         uint64          `json:"height"`
	TipHash        string          `json:"tip_hash"`
}

// NativeReserveSigningKeyMatches reports whether the configured 32-byte seed
// derives the exact official V31 reserve address. It never exposes key material.
func NativeReserveSigningKeyMatches(seedHex, reserve string) bool {
	seed, err := hex.DecodeString(strings.TrimSpace(seedHex))
	if err != nil || len(seed) != ed25519.SeedSize || reserve == "" {
		return false
	}
	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey := privateKey.Public().(ed25519.PublicKey)
	return core.Address(publicKey) == strings.TrimSpace(reserve)
}

// SignNativeReserveWithdrawal signs a V31-native transaction using only the
// canonical, ordinary, mature UTXOs owned by the configured native reserve.
// It never contacts Bitcoin Core and never broadcasts.
func SignNativeReserveWithdrawal(chain *core.Chain, configuredReserveAddress, seedHex string, req NativeReserveSignRequest) (NativeReserveSignResult, error) {
	var result NativeReserveSignResult
	if chain == nil || len(chain.Blocks) == 0 {
		return result, errors.New("V31 canonical chain is unavailable")
	}
	if req.NetworkID != "btc-native" || req.ChainID != core.NetworkID {
		return result, errors.New("withdrawal network is not the V31 native network")
	}
	reserve := strings.TrimSpace(configuredReserveAddress)
	if reserve == "" || req.ReserveAddress != reserve || !strings.HasPrefix(reserve, core.AddressPrefix) || len(reserve) != len(core.AddressPrefix)+64 || strings.Trim(reserve[len(core.AddressPrefix):], "0123456789abcdef") != "" {
		return result, errors.New("configured native reserve address mismatch")
	}
	if !strings.HasPrefix(req.Destination, core.AddressPrefix) || len(req.Destination) != len(core.AddressPrefix)+64 || strings.Trim(req.Destination[len(core.AddressPrefix):], "0123456789abcdef") != "" {
		return result, errors.New("invalid V31 native destination address")
	}
	if req.AmountSatoshis <= 0 || req.FeeSatoshis < 0 || req.AmountSatoshis > math.MaxInt64-req.FeeSatoshis || req.AmountSatoshis+req.FeeSatoshis > core.MaxSupply {
		return result, errors.New("invalid withdrawal amount or fee")
	}
	if len(req.Inputs) == 0 || len(req.Inputs) > 100 {
		return result, errors.New("native reserve withdrawal requires 1..100 reserved inputs")
	}
	seed, err := hex.DecodeString(strings.TrimSpace(seedHex))
	if err != nil || len(seed) != ed25519.SeedSize {
		return result, errors.New("V31 native reserve signing seed must be 32-byte hexadecimal")
	}
	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey := privateKey.Public().(ed25519.PublicKey)
	if core.Address(publicKey) != reserve {
		return result, errors.New("V31 signing key does not control the configured native reserve address")
	}

	nextHeight := uint64(len(chain.Blocks))
	seen := make(map[string]bool, len(req.Inputs))
	inputs := make([]core.TxInput, 0, len(req.Inputs))
	var inputTotal int64
	for _, selected := range req.Inputs {
		if len(selected.TxID) != 64 || strings.Trim(selected.TxID, "0123456789abcdef") != "" {
			return result, errors.New("invalid native reserve input txid")
		}
		outpoint := core.Outpoint{TxID: strings.ToLower(selected.TxID), Index: selected.Index}
		key := core.Key(outpoint)
		if seen[key] {
			return result, errors.New("duplicate native reserve input")
		}
		seen[key] = true
		utxo, ok := chain.UTXOs[key]
		if !ok || utxo.Output.Address != reserve || utxo.Output.OutputAssetID() != core.AssetID {
			return result, fmt.Errorf("reserved native UTXO %s is not in the canonical reserve wallet", key)
		}
		if utxo.Output.PoolID != "" || utxo.Output.AMMReservePoolID != "" || utxo.Output.LPTokenPoolID != "" {
			return result, errors.New("tagged liquidity or LP outputs cannot be spent by the ordinary reserve withdrawal path")
		}
		if utxo.Output.Value <= 0 || inputTotal > math.MaxInt64-utxo.Output.Value {
			return result, errors.New("native reserve input value overflow")
		}
		if utxo.Coinbase && (nextHeight < utxo.Height || nextHeight-utxo.Height < core.CoinbaseMaturity) {
			return result, errors.New("native reserve input is an immature coinbase output")
		}
		inputTotal += utxo.Output.Value
		inputs = append(inputs, core.TxInput{Previous: outpoint})
	}
	required := req.AmountSatoshis + req.FeeSatoshis
	if inputTotal < required {
		return result, errors.New("reserved native UTXOs do not cover amount plus fee")
	}
	change := inputTotal - required
	outputs := []core.TxOutput{{Value: req.AmountSatoshis, Address: req.Destination, AssetID: core.AssetID}}
	if change > 0 {
		outputs = append(outputs, core.TxOutput{Value: change, Address: reserve, AssetID: core.AssetID})
	}
	tx := core.Transaction{Inputs: inputs, Outputs: outputs}
	for i := range tx.Inputs {
		if err := core.SignInput(&tx, i, privateKey); err != nil {
			return result, err
		}
	}
	tx.RefreshID()
	if err := chain.ValidateTransaction(tx); err != nil {
		return result, fmt.Errorf("V31 consensus validation rejected native reserve withdrawal: %w", err)
	}
	return NativeReserveSignResult{
		NetworkID: req.NetworkID, ChainID: core.NetworkID, Signed: true, Broadcast: false,
		Transaction: tx, TxID: tx.ID, InputSatoshis: inputTotal,
		ChangeSatoshis: change, FeeSatoshis: req.FeeSatoshis,
		Height: uint64(len(chain.Blocks)-1), TipHash: chain.Blocks[len(chain.Blocks)-1].Hash,
	}, nil
}
