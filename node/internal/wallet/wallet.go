package wallet

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"

	"bitcoin-core-v3/internal/core"
)

type Wallet struct {
	PublicKey  string `json:"public_key"`
	PrivateKey string `json:"private_key"`
	Address    string `json:"address"`
}

func New() (*Wallet, error) {
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		return nil, e
	}
	return &Wallet{hex.EncodeToString(pub), hex.EncodeToString(priv), core.Address(pub)}, nil
}
func (w *Wallet) Save(path string) error {
	b, e := json.MarshalIndent(w, "", "  ")
	if e != nil {
		return e
	}
	return os.WriteFile(path, b, 0600)
}
func Load(path string) (*Wallet, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var w Wallet
	if e = json.Unmarshal(b, &w); e != nil {
		return nil, e
	}
	priv, e := hex.DecodeString(w.PrivateKey)
	if e != nil || len(priv) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid wallet private key")
	}
	pub := ed25519.PrivateKey(priv).Public().(ed25519.PublicKey)
	if core.Address(pub) != w.Address {
		return nil, errors.New("wallet address mismatch")
	}
	return &w, nil
}
func (w *Wallet) Private() ed25519.PrivateKey {
	b, _ := hex.DecodeString(w.PrivateKey)
	return ed25519.PrivateKey(b)
}

// walletSpendableForAsset rejects outputs that do not belong to this wallet and
// asset, and all consensus-tagged liquidity/AMM/LP outputs. Coinbase maturity
// and mempool reservations must already be enforced by the caller's chain view.
func (w *Wallet) walletSpendableForAsset(u core.UTXO, assetID string) bool {
	return u.Output.Address == w.Address &&
		u.Output.OutputAssetID() == assetID &&
		u.Output.Value > 0 &&
		u.Output.PoolID == "" &&
		u.Output.AMMReservePoolID == "" &&
		u.Output.LPTokenPoolID == ""
}

func checkedRequiredTotal(amount, fee int64) (int64, error) {
	if amount <= 0 || fee < 0 || amount > int64(^uint64(0)>>1)-fee {
		return 0, errors.New("invalid amount or fee overflow")
	}
	return amount + fee, nil
}

func (w *Wallet) CreateTransaction(utxos []core.UTXO, to string, amount, fee int64) (core.Transaction, error) {
	required, err := checkedRequiredTotal(amount, fee)
	if err != nil || to == "" {
		return core.Transaction{}, errors.New("invalid recipient, amount, or fee")
	}
	tx := core.Transaction{Outputs: []core.TxOutput{{Value: amount, Address: to}}}
	var total int64
	for _, u := range utxos {
		if !w.walletSpendableForAsset(u, core.AssetID) {
			continue
		}
		if total > int64(^uint64(0)>>1)-u.Output.Value {
			return core.Transaction{}, errors.New("native input total overflow")
		}
		tx.Inputs = append(tx.Inputs, core.TxInput{Previous: u.Outpoint})
		total += u.Output.Value
		if total >= required {
			break
		}
	}
	if total < required {
		return core.Transaction{}, errors.New("insufficient funds")
	}
	if change := total - amount - fee; change > 0 {
		tx.Outputs = append(tx.Outputs, core.TxOutput{Value: change, Address: w.Address})
	}
	for i := range tx.Inputs {
		if e := core.SignInput(&tx, i, w.Private()); e != nil {
			return tx, e
		}
	}
	tx.RefreshID()
	return tx, nil
}

// CreateAssetTransaction builds a transaction using only UTXOs of assetID.
// It does not mint assets: callers must supply existing, consensus-valid UTXOs.
func (w *Wallet) CreateAssetTransaction(utxos []core.UTXO, to, assetID string, amount, fee int64) (core.Transaction, error) {
	required, err := checkedRequiredTotal(amount, fee)
	if assetID == "" || err != nil || to == "" {
		return core.Transaction{}, errors.New("invalid asset id, recipient, amount, or fee")
	}
	tx := core.Transaction{Outputs: []core.TxOutput{{Value: amount, Address: to, AssetID: assetID}}}
	var total int64
	for _, u := range utxos {
		if !w.walletSpendableForAsset(u, assetID) {
			continue
		}
		if total > int64(^uint64(0)>>1)-u.Output.Value {
			return core.Transaction{}, errors.New("asset input total overflow")
		}
		tx.Inputs = append(tx.Inputs, core.TxInput{Previous: u.Outpoint})
		total += u.Output.Value
		if total >= required {
			break
		}
	}
	if total < required {
		return core.Transaction{}, errors.New("insufficient funds for requested asset")
	}
	if change := total - amount - fee; change > 0 {
		tx.Outputs = append(tx.Outputs, core.TxOutput{Value: change, Address: w.Address, AssetID: assetID})
	}
	for i := range tx.Inputs {
		if err := core.SignInput(&tx, i, w.Private()); err != nil {
			return tx, err
		}
	}
	tx.RefreshID()
	return tx, nil
}
