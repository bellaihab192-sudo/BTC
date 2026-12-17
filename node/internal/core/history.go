package core

import (
	"crypto/ed25519"
	"encoding/hex"
	"sort"
)

// WalletTransaction is a wallet-oriented view over confirmed and pending transactions.
type WalletTransaction struct {
	TxID            string `json:"txid"`
	Status          string `json:"status"`
	Height          uint64 `json:"height,omitempty"`
	Timestamp       int64  `json:"timestamp"`
	Confirmations   uint64 `json:"confirmations"`
	SentSatoshi     int64  `json:"sent_satoshi"`
	ReceivedSatoshi int64  `json:"received_satoshi"`
	FeeSatoshi      int64  `json:"fee_satoshi"`
}

// WalletHistory derives history from block data and the node's current mempool.
// It does not persist a separate index, so results remain reproducible from chain data.
func (c *Chain) WalletHistory(address string, pending []Transaction) []WalletTransaction {
	previous := make(map[string]TxOutput)
	entries := make([]WalletTransaction, 0)
	currentHeight := uint64(0)
	if len(c.Blocks) > 0 {
		currentHeight = uint64(len(c.Blocks) - 1)
	}
	appendTx := func(tx Transaction, status string, height uint64, timestamp int64) {
		var inTotal, outTotal, sent, received int64
		involved := false
		for _, in := range tx.Inputs {
			if prev, ok := previous[Key(in.Previous)]; ok {
				inTotal += prev.Value
				if prev.Address == address {
					sent += prev.Value
					involved = true
				}
			}
			if pub, err := hex.DecodeString(in.PublicKey); err == nil && len(pub) == ed25519.PublicKeySize && Address(ed25519.PublicKey(pub)) == address {
				involved = true
			}
		}
		for _, out := range tx.Outputs {
			outTotal += out.Value
			if out.Address == address {
				received += out.Value
				involved = true
			}
		}
		if involved {
			var confirmations uint64
			if status == "confirmed" && currentHeight >= height {
				confirmations = currentHeight - height + 1
			}
			fee := inTotal - outTotal
			if fee < 0 {
				fee = 0
			}
			entries = append(entries, WalletTransaction{TxID: tx.ID, Status: status, Height: height, Timestamp: timestamp, Confirmations: confirmations, SentSatoshi: sent, ReceivedSatoshi: received, FeeSatoshi: fee})
		}
	}
	for _, block := range c.Blocks {
		for _, tx := range block.Transactions {
			appendTx(tx, "confirmed", block.Height, block.Timestamp)
			for i, out := range tx.Outputs {
				previous[Key(Outpoint{TxID: tx.ID, Index: uint32(i)})] = out
			}
		}
	}
	for _, tx := range pending {
		appendTx(tx, "pending", 0, 0)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Status != entries[j].Status {
			return entries[i].Status == "pending"
		}
		if entries[i].Timestamp != entries[j].Timestamp {
			return entries[i].Timestamp > entries[j].Timestamp
		}
		return entries[i].TxID < entries[j].TxID
	})
	return entries
}
