package core

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strings"
	"time"
)

const (
	NetworkID                   = "btc-mainnet-v10"
	AssetID                     = "btc:native"
	Symbol                      = "BTC"
	AddressPrefix               = "btc"
	Unit                  int64 = 100_000_000
	MaxSupply             int64 = 21_000_000 * Unit
	HalvingInterval             = 210_000
	DifficultyInterval          = 10
	CoinbaseMaturity            = uint64(100)
	TargetBlockSeconds          = int64(60)
	InitialReward         int64 = 3_809_532_887
	GenesisReserve        int64 = 5_000_000 * Unit
	GenesisReserveAddress       = "btc6a296345425b9f4f2d37b7124809986c01547ed7e40feb5c22e67a66d97f337d"
)

type Outpoint struct {
	TxID  string `json:"txid"`
	Index uint32 `json:"index"`
}
type TxInput struct {
	Previous  Outpoint `json:"previous"`
	PublicKey string   `json:"public_key"`
	Signature string   `json:"signature"`
}
type TxOutput struct {
	Value            int64  `json:"value"`
	Address          string `json:"address"`
	AssetID          string `json:"asset_id,omitempty"`            // empty is the legacy/native BTC asset
	PoolID           string `json:"liquidity_pool_id,omitempty"`   // non-empty outputs are native BTC liquidity reserves
	AMMReservePoolID string `json:"amm_reserve_pool_id,omitempty"` // canonical two-asset AMM reserve UTXO tag
	LPTokenPoolID    string `json:"lp_token_pool_id,omitempty"`    // consensus-issued LP share UTXO tag
}

// OutputAssetID resolves legacy outputs to the native BTC asset without changing
// their serialized representation or the existing genesis/transaction IDs.
func (o TxOutput) OutputAssetID() string {
	if o.AssetID == "" {
		return AssetID
	}
	return o.AssetID
}

// LPAssetID is a deterministic, domain-separated asset identifier for one pool.
func LPAssetID(poolID string) string {
	h := sha256.Sum256([]byte("bitcoin-btc/lp-asset/v1\x00" + poolID))
	return "lp:" + hex.EncodeToString(h[:16])
}

func validAssetID(id string) bool {
	if len(id) < 3 || len(id) > 96 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == ':' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return strings.Contains(id, ":")
}

type Transaction struct {
	Inputs          []TxInput  `json:"inputs"`
	Outputs         []TxOutput `json:"outputs"`
	LiquidityAction string     `json:"liquidity_action,omitempty"` // add or remove; validated by block consensus
	AMMAction       string     `json:"amm_action,omitempty"`       // pool_create: consensus-committed pool registry event
	AMMPoolID       string     `json:"amm_pool_id,omitempty"`
	AMMAsset0       string     `json:"amm_asset0,omitempty"`
	AMMAsset1       string     `json:"amm_asset1,omitempty"`
	AMMFeeBPS       int64      `json:"amm_fee_bps,omitempty"`
	AMMFeeAsset     string     `json:"amm_fee_asset,omitempty"`
	PoolID          string     `json:"liquidity_pool_id,omitempty"`
	CoinbaseHeight  uint64     `json:"coinbase_height,omitempty"`
	ID              string     `json:"id"`
}
type EVMBlockCommitment struct {
	Version          uint32   `json:"version"`
	Transactions     [][]byte `json:"transactions,omitempty"`
	StateRoot        string   `json:"state_root"`
	TransactionsRoot string   `json:"transactions_root"`
	ReceiptsRoot     string   `json:"receipts_root"`
	LogsBloom        string   `json:"logs_bloom"`
	GasUsed          uint64   `json:"gas_used"`
}

type Block struct {
	EVM          *EVMBlockCommitment `json:"evm,omitempty"`
	NetworkID    string        `json:"network_id"`
	Height       uint64        `json:"height"`
	Timestamp    int64         `json:"timestamp"`
	PrevHash     string        `json:"prev_hash"`
	Nonce        uint64        `json:"nonce"`
	Transactions []Transaction `json:"transactions"`
	Hash         string        `json:"hash"`
}
type UTXO struct {
	Outpoint Outpoint `json:"outpoint"`
	Output   TxOutput `json:"output"`
	Coinbase bool     `json:"coinbase"`
	Height   uint64   `json:"height"`
}

type AMMPoolRegistration struct {
	ID     string `json:"pool_id"`
	Asset0 string `json:"asset0"`
	Asset1 string `json:"asset1"`
	FeeBPS int64  `json:"fee_bps"`
	TxID   string `json:"created_by_txid"`
	Height uint64 `json:"created_at_height"`
}

type Chain struct {
	Blocks   []Block                        `json:"blocks"`
	UTXOs    map[string]UTXO                `json:"utxos"`
	AMMPools map[string]AMMPoolRegistration `json:"amm_pools"`
	// AMMFeeAccrued stores consensus-derived, unclaimed fees by pool and asset.
	// Keys are poolID + "|" + assetID; values are base units.
	AMMFeeAccrued map[string]int64 `json:"amm_fee_accrued,omitempty"`
	AMMFeeClaims  map[string]int64 `json:"amm_fee_claims,omitempty"`
	// AMMFeeRemainder carries integer-division dust forward for later LP allocations.
	AMMFeeRemainder map[string]int64 `json:"amm_fee_remainder,omitempty"`
	Issued          int64            `json:"issued"`
	Difficulty      int              `json:"difficulty"`
}

func Key(out Outpoint) string { return out.TxID + ":" + fmt.Sprint(out.Index) }
func Address(pub ed25519.PublicKey) string {
	h := sha256.Sum256(pub)
	return AddressPrefix + hex.EncodeToString(h[:])
}
func Reward(height uint64) int64 {
	r := InitialReward
	for i := uint64(0); i < height/HalvingInterval; i++ {
		r /= 2
	}
	return r
}
func txID(tx Transaction) string { tx.ID = ""; b, _ := json.Marshal(tx); return DoubleHash(b) }
func DoubleHash(b []byte) string {
	a := sha256.Sum256(b)
	c := sha256.Sum256(a[:])
	return hex.EncodeToString(c[:])
}

func (tx Transaction) signingBytes(input int) []byte {
	copyTx := tx
	// Inputs is a slice: clone it before clearing signature fields, otherwise
	// validation mutates the transaction already committed into the block.
	copyTx.Inputs = append([]TxInput(nil), tx.Inputs...)
	copyTx.ID = ""
	for i := range copyTx.Inputs {
		copyTx.Inputs[i].Signature = ""
		if i != input {
			copyTx.Inputs[i].PublicKey = ""
		}
	}
	// Bind the signature to this input while keeping signatures independent of input order.
	b, _ := json.Marshal(struct {
		Tx    Transaction `json:"tx"`
		Input int         `json:"input"`
	}{copyTx, input})
	return b
}
func SignInput(tx *Transaction, input int, private ed25519.PrivateKey) error {
	if input < 0 || input >= len(tx.Inputs) {
		return errors.New("input index out of range")
	}
	pub := private.Public().(ed25519.PublicKey)
	tx.Inputs[input].PublicKey = hex.EncodeToString(pub)
	tx.Inputs[input].Signature = hex.EncodeToString(ed25519.Sign(private, tx.signingBytes(input)))
	tx.ID = txID(*tx)
	return nil
}
func (tx *Transaction) RefreshID() { tx.ID = txID(*tx) }

func (tx Transaction) Validate(utxos map[string]UTXO) error {
	if err := validateAMMMetadata(tx); err != nil {
		return err
	}
	if tx.CoinbaseHeight != 0 {
		return errors.New("coinbase metadata on regular transaction")
	}
	if len(tx.Inputs) == 0 || len(tx.Outputs) == 0 {
		return errors.New("transaction needs inputs and outputs")
	}
	if tx.ID != txID(tx) {
		return errors.New("transaction id mismatch")
	}
	inTotals := map[string]int64{}
	outTotals := map[string]int64{}
	seen := map[string]bool{}
	for i, in := range tx.Inputs {
		k := Key(in.Previous)
		if seen[k] {
			return errors.New("duplicate input")
		}
		seen[k] = true
		u, ok := utxos[k]
		if !ok {
			return fmt.Errorf("unknown or spent input %s", k)
		}
		pubBytes, e := hex.DecodeString(in.PublicKey)
		if e != nil || len(pubBytes) != ed25519.PublicKeySize {
			return errors.New("invalid public key")
		}
		pub := ed25519.PublicKey(pubBytes)
		if Address(pub) != u.Output.Address {
			return errors.New("input owner mismatch")
		}
		sig, e := hex.DecodeString(in.Signature)
		if e != nil || !ed25519.Verify(pub, tx.signingBytes(i), sig) {
			return errors.New("invalid signature")
		}
		asset := u.Output.OutputAssetID()
		if u.Output.LPTokenPoolID != "" && asset != LPAssetID(u.Output.LPTokenPoolID) {
			return errors.New("input LP token has invalid pool tag or asset id")
		}
		if !validAssetID(asset) || u.Output.Value <= 0 || inTotals[asset] > math.MaxInt64-u.Output.Value {
			return errors.New("invalid input asset or value overflow")
		}
		inTotals[asset] += u.Output.Value
	}
	for _, o := range tx.Outputs {
		asset := o.OutputAssetID()
		if o.Value <= 0 || !strings.HasPrefix(o.Address, "btc") || !validAssetID(asset) {
			return errors.New("invalid output asset, value, or address")
		}
		if o.LPTokenPoolID != "" && asset != LPAssetID(o.LPTokenPoolID) {
			return errors.New("LP token output has invalid pool tag or asset id")
		}
		if outTotals[asset] > math.MaxInt64-o.Value {
			return errors.New("output value overflow")
		}
		outTotals[asset] += o.Value
	}
	if tx.LiquidityAction != "" && (len(tx.PoolID) == 0 || len(tx.PoolID) > 64 || strings.Trim(tx.PoolID, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_") != "") {
		return errors.New("invalid liquidity pool id")
	}
	if tx.LiquidityAction != "" && tx.LiquidityAction != "add" && tx.LiquidityAction != "remove" {
		return errors.New("unknown liquidity action")
	}
	for _, o := range tx.Outputs {
		if o.PoolID != "" && (len(o.PoolID) > 64 || strings.Trim(o.PoolID, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_") != "") {
			return errors.New("invalid output liquidity pool id")
		}
	}
	for asset, outTotal := range outTotals {
		if outTotal > inTotals[asset] && !((tx.AMMAction == "pool_fund" || tx.AMMAction == "pool_add") && asset == LPAssetID(tx.AMMPoolID) && inTotals[asset] == 0) && !(tx.AMMAction == "pool_fee_claim" && asset == tx.AMMFeeAsset && inTotals[asset] == 0) {
			return fmt.Errorf("outputs exceed inputs for asset %s", asset)
		}
	}
	return nil
}

// validateLiquidityTransition makes native-coin liquidity accounting consensus-derived.
// Deposits convert ordinary BTC UTXOs into pool-tagged UTXOs; withdrawals consume
// only that pool's tagged UTXOs and return ordinary BTC outputs to the signed owner.
func validateLiquidityTransition(tx Transaction, utxos map[string]UTXO) error {
	var taggedInputs, taggedOutputs int
	owner := ""
	for _, in := range tx.Inputs {
		u, ok := utxos[Key(in.Previous)]
		if !ok {
			return errors.New("missing input")
		}
		if tx.LiquidityAction == "add" || tx.LiquidityAction == "remove" {
			if owner == "" {
				owner = u.Output.Address
			} else if owner != u.Output.Address {
				return errors.New("liquidity operation inputs must have one owner")
			}
		}
		if (tx.LiquidityAction != "" || u.Output.PoolID != "") && u.Output.OutputAssetID() != AssetID {
			return errors.New("native liquidity operations cannot use non-native assets")
		}
		if u.Output.PoolID != "" {
			taggedInputs++
			if tx.LiquidityAction != "remove" || u.Output.PoolID != tx.PoolID {
				return errors.New("pool reserve can only be withdrawn through matching remove action")
			}
		} else if tx.LiquidityAction == "remove" {
			return errors.New("liquidity withdrawal cannot mix ordinary inputs")
		}
	}
	for _, out := range tx.Outputs {
		if (tx.LiquidityAction != "" || out.PoolID != "") && out.OutputAssetID() != AssetID {
			return errors.New("native liquidity operations cannot create non-native reserves")
		}
		if tx.LiquidityAction != "" && out.Address != owner {
			return errors.New("liquidity deposit or withdrawal outputs must remain with the reserve owner")
		}
		if out.PoolID != "" {
			taggedOutputs++
			if tx.LiquidityAction != "add" || out.PoolID != tx.PoolID {
				return errors.New("reserve output requires matching add action")
			}
		}
	}
	switch tx.LiquidityAction {
	case "":
		if taggedInputs != 0 || taggedOutputs != 0 {
			return errors.New("liquidity reserves require explicit consensus action")
		}
	case "add":
		if taggedInputs != 0 || taggedOutputs == 0 {
			return errors.New("add requires ordinary inputs and at least one tagged reserve output")
		}
	case "remove":
		if taggedInputs == 0 || taggedOutputs != 0 {
			return errors.New("remove requires matching reserve inputs and ordinary outputs")
		}
	}
	return nil
}

func validateAMMMetadata(tx Transaction) error {
	if tx.AMMAction == "" {
		if tx.AMMPoolID != "" || tx.AMMAsset0 != "" || tx.AMMAsset1 != "" || tx.AMMFeeBPS != 0 || tx.AMMFeeAsset != "" {
			return errors.New("AMM metadata requires an explicit action")
		}
		return nil
	}
	switch tx.AMMAction {
	case "pool_create":
		if tx.AMMPoolID == "" || len(tx.AMMPoolID) > 96 || strings.Trim(tx.AMMPoolID, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_: ") != "" {
			return errors.New("invalid AMM pool id")
		}
		if !validAssetID(tx.AMMAsset0) || !validAssetID(tx.AMMAsset1) || tx.AMMAsset0 >= tx.AMMAsset1 {
			return errors.New("AMM assets must be valid and in canonical ascending order")
		}
		if tx.AMMAsset0 == LPAssetID(tx.AMMPoolID) || tx.AMMAsset1 == LPAssetID(tx.AMMPoolID) {
			return errors.New("pool cannot use its own LP share asset as a reserve asset")
		}
		if tx.AMMFeeAsset != "" {
			return errors.New("pool creation cannot set a fee payout asset")
		}
		if tx.AMMFeeBPS < 0 || tx.AMMFeeBPS > 1000 {
			return errors.New("AMM fee must be between 0 and 1000 basis points")
		}
	case "pool_fund", "pool_add", "pool_remove", "pool_close", "pool_swap":
		if tx.AMMPoolID == "" || len(tx.AMMPoolID) > 96 || strings.Trim(tx.AMMPoolID, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_: ") != "" {
			return errors.New("invalid AMM pool id")
		}
		if tx.AMMAsset0 != "" || tx.AMMAsset1 != "" || tx.AMMFeeBPS != 0 || tx.AMMFeeAsset != "" {
			return errors.New("fund/close/swap action cannot redefine pool configuration")
		}
	case "pool_fee_claim":
		if tx.AMMPoolID == "" || len(tx.AMMPoolID) > 96 || strings.Trim(tx.AMMPoolID, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_: ") != "" {
			return errors.New("invalid AMM pool id")
		}
		if !validAssetID(tx.AMMFeeAsset) || tx.AMMAsset0 != "" || tx.AMMAsset1 != "" || tx.AMMFeeBPS != 0 {
			return errors.New("invalid AMM fee claim metadata")
		}
	default:
		return errors.New("unknown AMM consensus action")
	}
	return nil
}

// validateAMMTransition makes pool funding and full closure canonical UTXO
// transitions. Partial withdrawals and swaps remain disabled until LP shares
// and fee accounting are implemented in a later consensus upgrade.
func validateAMMTransition(tx Transaction, utxos map[string]UTXO, pools map[string]AMMPoolRegistration) error {
	lpInputs := map[string]int64{}
	lpOutputs := map[string]int64{}
	for _, in := range tx.Inputs {
		u := utxos[Key(in.Previous)]
		if poolID := u.Output.LPTokenPoolID; poolID != "" {
			if u.Output.OutputAssetID() != LPAssetID(poolID) || u.Output.Value <= 0 || lpInputs[poolID] > math.MaxInt64-u.Output.Value {
				return errors.New("invalid LP token input")
			}
			lpInputs[poolID] += u.Output.Value
		}
	}
	for _, out := range tx.Outputs {
		if poolID := out.LPTokenPoolID; poolID != "" {
			if out.OutputAssetID() != LPAssetID(poolID) || out.Value <= 0 || lpOutputs[poolID] > math.MaxInt64-out.Value {
				return errors.New("invalid LP token output")
			}
			lpOutputs[poolID] += out.Value
		}
	}
	for poolID := range lpInputs {
		if _, ok := pools[poolID]; !ok {
			return errors.New("LP input references an unregistered pool")
		}
	}
	for poolID := range lpOutputs {
		if _, ok := pools[poolID]; !ok {
			return errors.New("LP output references an unregistered pool")
		}
	}
	for poolID := range pools {
		asset := LPAssetID(poolID)
		for _, in := range tx.Inputs {
			u := utxos[Key(in.Previous)]
			if u.Output.OutputAssetID() == asset && u.Output.LPTokenPoolID != poolID {
				return errors.New("LP asset input is missing its canonical pool tag")
			}
		}
		for _, out := range tx.Outputs {
			if out.OutputAssetID() == asset && out.LPTokenPoolID != poolID {
				return errors.New("LP asset output is missing its canonical pool tag")
			}
		}
	}
	for poolID, amount := range lpInputs {
		if tx.AMMAction != "pool_close" && tx.AMMAction != "pool_remove" && lpOutputs[poolID] != amount {
			return errors.New("LP share transfers must conserve the full pool-tagged supply")
		}
	}
	for poolID, amount := range lpOutputs {
		if _, hadInput := lpInputs[poolID]; !hadInput && !((tx.AMMAction == "pool_fund" || tx.AMMAction == "pool_add") && poolID == tx.AMMPoolID) {
			return errors.New("LP shares may only be issued by canonical pool funding")
		}
		if tx.AMMAction != "pool_fund" && tx.AMMAction != "pool_add" && tx.AMMAction != "pool_remove" && tx.AMMAction != "pool_close" && lpInputs[poolID] != amount {
			return errors.New("LP share transfer changes supply")
		}
	}
	for _, in := range tx.Inputs {
		u := utxos[Key(in.Previous)]
		if u.Output.AMMReservePoolID != "" && tx.AMMAction != "pool_close" && tx.AMMAction != "pool_swap" && tx.AMMAction != "pool_add" && tx.AMMAction != "pool_remove" {
			return errors.New("AMM reserve UTXO can only be spent by pool_close or pool_swap")
		}
	}
	for _, out := range tx.Outputs {
		if out.AMMReservePoolID != "" && tx.AMMAction != "pool_fund" && tx.AMMAction != "pool_swap" && tx.AMMAction != "pool_add" && tx.AMMAction != "pool_remove" {
			return errors.New("AMM reserve output requires pool_fund or pool_swap action")
		}
	}
	if tx.AMMAction == "" || tx.AMMAction == "pool_create" {
		return nil
	}
	pool, ok := pools[tx.AMMPoolID]
	if !ok {
		return errors.New("AMM pool is not registered in canonical state")
	}
	if tx.AMMAction == "pool_fee_claim" {
		return validateAMMFeeClaimShape(tx, utxos, pool)
	}
	reserveByAsset := map[string]int64{}
	reserveOwners := map[string]bool{}
	for _, u := range utxos {
		if u.Output.AMMReservePoolID == tx.AMMPoolID {
			asset := u.Output.OutputAssetID()
			if reserveByAsset[asset] > math.MaxInt64-u.Output.Value {
				return errors.New("AMM reserve overflow")
			}
			reserveByAsset[asset] += u.Output.Value
			reserveOwners[u.Output.Address] = true
		}
	}
	switch tx.AMMAction {
	case "pool_fund":
		if reserveByAsset[pool.Asset0] != 0 || reserveByAsset[pool.Asset1] != 0 {
			return errors.New("pool already funded; additional deposits await LP accounting")
		}
		owner := ""
		for _, in := range tx.Inputs {
			u := utxos[Key(in.Previous)]
			if u.Output.AMMReservePoolID != "" {
				return errors.New("pool_fund cannot consume existing AMM reserves")
			}
			if owner == "" {
				owner = u.Output.Address
			} else if owner != u.Output.Address {
				return errors.New("pool funding inputs must have one owner")
			}
		}
		funded := map[string]int64{}
		for _, out := range tx.Outputs {
			if out.AMMReservePoolID == "" {
				continue
			}
			if out.AMMReservePoolID != tx.AMMPoolID || out.Address != owner {
				return errors.New("funded reserve outputs must belong to the funding owner and selected pool")
			}
			asset := out.OutputAssetID()
			if asset != pool.Asset0 && asset != pool.Asset1 {
				return errors.New("pool funding contains an asset outside the registered pair")
			}
			if funded[asset] > math.MaxInt64-out.Value {
				return errors.New("funding amount overflow")
			}
			funded[asset] += out.Value
		}
		if funded[pool.Asset0] <= 0 || funded[pool.Asset1] <= 0 {
			return errors.New("pool funding requires positive reserves of both registered assets")
		}
		for _, u := range utxos {
			if u.Output.LPTokenPoolID == tx.AMMPoolID {
				return errors.New("LP shares already issued for this pool")
			}
		}
		shares := new(big.Int).Mul(big.NewInt(funded[pool.Asset0]), big.NewInt(funded[pool.Asset1]))
		shares.Sqrt(shares)
		if !shares.IsInt64() || shares.Sign() <= 0 {
			return errors.New("initial LP share amount invalid")
		}
		var minted int64
		for _, out := range tx.Outputs {
			if out.OutputAssetID() == LPAssetID(tx.AMMPoolID) {
				if out.LPTokenPoolID != tx.AMMPoolID || out.Address != owner {
					return errors.New("initial LP shares must be tagged and issued to funding owner")
				}
				if minted > math.MaxInt64-out.Value {
					return errors.New("LP issuance overflow")
				}
				minted += out.Value
			} else if out.LPTokenPoolID != "" {
				return errors.New("LP token tag does not match its asset")
			}
		}
		if minted != shares.Int64() {
			return fmt.Errorf("initial LP issuance mismatch: expected %d", shares.Int64())
		}
	case "pool_add":
		return validateAMMAddLiquidity(tx, utxos, pool, reserveByAsset, reserveOwners)
	case "pool_remove":
		return validateAMMRemoveLiquidity(tx, utxos, pool, reserveByAsset, reserveOwners)
	case "pool_swap":
		return validateAMMSwap(tx, utxos, pool, reserveByAsset, reserveOwners)
	case "pool_close":
		if len(reserveOwners) != 1 {
			return errors.New("pool close requires a funded pool with one reserve owner")
		}
		owner := ""
		for a := range reserveOwners {
			owner = a
		}
		var outstandingShares, consumedShares int64
		for _, u := range utxos {
			if u.Output.LPTokenPoolID == tx.AMMPoolID {
				if u.Output.OutputAssetID() != LPAssetID(tx.AMMPoolID) || u.Output.Value <= 0 || u.Output.Address != owner {
					return errors.New("pool_close requires all LP shares returned to the reserve owner")
				}
				if outstandingShares > math.MaxInt64-u.Output.Value {
					return errors.New("LP supply overflow")
				}
				outstandingShares += u.Output.Value
			}
		}
		spent := map[string]int64{}
		for _, in := range tx.Inputs {
			u := utxos[Key(in.Previous)]
			if u.Output.LPTokenPoolID == tx.AMMPoolID {
				if u.Output.Address != owner || u.Output.OutputAssetID() != LPAssetID(tx.AMMPoolID) {
					return errors.New("pool_close LP owner mismatch")
				}
				consumedShares += u.Output.Value
				continue
			}
			if u.Output.AMMReservePoolID != tx.AMMPoolID || u.Output.Address != owner {
				return errors.New("pool_close must consume every reserve UTXO from the registered pool owner")
			}
			asset := u.Output.OutputAssetID()
			spent[asset] += u.Output.Value
		}
		if outstandingShares != consumedShares {
			return errors.New("pool_close must burn every outstanding LP share")
		}
		if spent[pool.Asset0] != reserveByAsset[pool.Asset0] || spent[pool.Asset1] != reserveByAsset[pool.Asset1] {
			return errors.New("pool_close must consume all reserves of both assets")
		}
		returned := map[string]int64{}
		for _, out := range tx.Outputs {
			if out.AMMReservePoolID != "" || out.Address != owner {
				return errors.New("pool_close outputs must return ordinary assets to the reserve owner")
			}
			asset := out.OutputAssetID()
			if asset != pool.Asset0 && asset != pool.Asset1 {
				return errors.New("pool_close output is outside the registered pair")
			}
			returned[asset] += out.Value
		}
		if returned[pool.Asset0] != reserveByAsset[pool.Asset0] || returned[pool.Asset1] != reserveByAsset[pool.Asset1] {
			return errors.New("pool_close must return the exact reserve balances")
		}
	}
	return nil
}

// validateAMMAddLiquidity atomically replaces every reserve UTXO, adds balanced
// assets from one provider, and mints LP shares at the pre-transaction pool ratio.
func validateAMMAddLiquidity(tx Transaction, utxos map[string]UTXO, pool AMMPoolRegistration, reserves map[string]int64, owners map[string]bool) error {
	if len(owners) != 1 || reserves[pool.Asset0] <= 0 || reserves[pool.Asset1] <= 0 {
		return errors.New("pool_add requires a funded pool with one reserve owner")
	}
	reserveOwner := ""
	for owner := range owners {
		reserveOwner = owner
	}
	provider := ""
	spent := map[string]int64{}
	lpSupply := int64(0)
	for _, u := range utxos {
		if u.Output.LPTokenPoolID == pool.ID {
			if u.Output.OutputAssetID() != LPAssetID(pool.ID) || u.Output.Value <= 0 || lpSupply > math.MaxInt64-u.Output.Value {
				return errors.New("invalid existing LP supply")
			}
			lpSupply += u.Output.Value
		}
	}
	if lpSupply <= 0 {
		return errors.New("pool_add requires existing LP shares")
	}
	for _, in := range tx.Inputs {
		u, ok := utxos[Key(in.Previous)]
		if !ok {
			return errors.New("pool_add input missing")
		}
		if u.Output.AMMReservePoolID == pool.ID {
			if u.Output.Address != reserveOwner {
				return errors.New("pool_add reserve owner mismatch")
			}
			spent[u.Output.OutputAssetID()] += u.Output.Value
		} else if u.Output.AMMReservePoolID != "" || u.Output.LPTokenPoolID != "" {
			return errors.New("pool_add cannot consume another pool reserve or LP share")
		} else {
			if provider == "" {
				provider = u.Output.Address
			} else if provider != u.Output.Address {
				return errors.New("pool_add provider inputs must have one owner")
			}
		}
	}
	if spent[pool.Asset0] != reserves[pool.Asset0] || spent[pool.Asset1] != reserves[pool.Asset1] {
		return errors.New("pool_add must consume every reserve UTXO")
	}
	if provider == "" {
		return errors.New("pool_add requires provider inputs")
	}
	newReserves := map[string]int64{}
	providerOutputs := map[string]int64{}
	minted := int64(0)
	for _, out := range tx.Outputs {
		asset := out.OutputAssetID()
		if out.LPTokenPoolID != "" {
			if out.LPTokenPoolID != pool.ID || asset != LPAssetID(pool.ID) || out.Address != provider || minted > math.MaxInt64-out.Value {
				return errors.New("pool_add LP shares must be minted to provider")
			}
			minted += out.Value
		} else if out.AMMReservePoolID != "" {
			if out.AMMReservePoolID != pool.ID || out.Address != reserveOwner || (asset != pool.Asset0 && asset != pool.Asset1) {
				return errors.New("pool_add reserve outputs must preserve pool and reserve owner")
			}
			newReserves[asset] += out.Value
		} else {
			if out.Address != provider {
				return errors.New("pool_add change must return to provider")
			}
			providerOutputs[asset] += out.Value
		}
	}
	add0, add1 := newReserves[pool.Asset0]-reserves[pool.Asset0], newReserves[pool.Asset1]-reserves[pool.Asset1]
	if add0 <= 0 || add1 <= 0 {
		return errors.New("pool_add requires positive additions to both reserves")
	}
	m0 := new(big.Int).Mul(big.NewInt(add0), big.NewInt(lpSupply))
	m0.Quo(m0, big.NewInt(reserves[pool.Asset0]))
	m1 := new(big.Int).Mul(big.NewInt(add1), big.NewInt(lpSupply))
	m1.Quo(m1, big.NewInt(reserves[pool.Asset1]))
	if m0.Cmp(m1) != 0 {
		return errors.New("pool_add amounts must match the existing reserve ratio")
	}
	if !m0.IsInt64() || m0.Sign() <= 0 || minted != m0.Int64() {
		return fmt.Errorf("pool_add LP issuance mismatch: expected %s", m0.String())
	}
	return nil
}

// validateAMMRemoveLiquidity burns the holder's LP inputs and pays a strictly
// proportional share of both reserves, while atomically recreating remaining reserves.
func validateAMMRemoveLiquidity(tx Transaction, utxos map[string]UTXO, pool AMMPoolRegistration, reserves map[string]int64, owners map[string]bool) error {
	if len(owners) != 1 || reserves[pool.Asset0] <= 0 || reserves[pool.Asset1] <= 0 {
		return errors.New("pool_remove requires a funded pool with one reserve owner")
	}
	reserveOwner := ""
	for owner := range owners {
		reserveOwner = owner
	}
	lpHolder := ""
	burn := int64(0)
	spent := map[string]int64{}
	lpSupply := int64(0)
	for _, u := range utxos {
		if u.Output.LPTokenPoolID == pool.ID {
			if u.Output.OutputAssetID() != LPAssetID(pool.ID) || u.Output.Value <= 0 || lpSupply > math.MaxInt64-u.Output.Value {
				return errors.New("invalid LP supply")
			}
			lpSupply += u.Output.Value
		}
	}
	if lpSupply <= 0 {
		return errors.New("pool_remove has no outstanding LP shares")
	}
	for _, in := range tx.Inputs {
		u, ok := utxos[Key(in.Previous)]
		if !ok {
			return errors.New("pool_remove input missing")
		}
		if u.Output.LPTokenPoolID == pool.ID {
			if u.Output.OutputAssetID() != LPAssetID(pool.ID) {
				return errors.New("invalid LP burn input")
			}
			if lpHolder == "" {
				lpHolder = u.Output.Address
			} else if lpHolder != u.Output.Address {
				return errors.New("pool_remove requires one LP holder")
			}
			if burn > math.MaxInt64-u.Output.Value {
				return errors.New("LP burn overflow")
			}
			burn += u.Output.Value
		} else if u.Output.AMMReservePoolID == pool.ID {
			if u.Output.Address != reserveOwner {
				return errors.New("pool_remove reserve owner mismatch")
			}
			spent[u.Output.OutputAssetID()] += u.Output.Value
		} else {
			return errors.New("pool_remove accepts only this pool reserves and LP shares")
		}
	}
	if lpHolder == "" || burn <= 0 || burn >= lpSupply {
		return errors.New("pool_remove burn must be positive and leave LP shares outstanding")
	}
	if spent[pool.Asset0] != reserves[pool.Asset0] || spent[pool.Asset1] != reserves[pool.Asset1] {
		return errors.New("pool_remove must consume every reserve UTXO")
	}
	want0 := new(big.Int).Mul(big.NewInt(reserves[pool.Asset0]), big.NewInt(burn))
	want0.Quo(want0, big.NewInt(lpSupply))
	want1 := new(big.Int).Mul(big.NewInt(reserves[pool.Asset1]), big.NewInt(burn))
	want1.Quo(want1, big.NewInt(lpSupply))
	if !want0.IsInt64() || !want1.IsInt64() || want0.Sign() <= 0 || want1.Sign() <= 0 {
		return errors.New("pool_remove amount rounds to zero or overflows")
	}
	newReserves := map[string]int64{}
	payouts := map[string]int64{}
	for _, out := range tx.Outputs {
		asset := out.OutputAssetID()
		if out.LPTokenPoolID != "" {
			return errors.New("pool_remove cannot mint or return LP shares")
		}
		if out.AMMReservePoolID != "" {
			if out.AMMReservePoolID != pool.ID || out.Address != reserveOwner || (asset != pool.Asset0 && asset != pool.Asset1) {
				return errors.New("pool_remove reserve outputs must preserve pool owner")
			}
			newReserves[asset] += out.Value
		} else {
			if out.Address != lpHolder || (asset != pool.Asset0 && asset != pool.Asset1) {
				return errors.New("pool_remove payouts must go to LP holder")
			}
			payouts[asset] += out.Value
		}
	}
	if newReserves[pool.Asset0] <= 0 || newReserves[pool.Asset1] <= 0 {
		return errors.New("pool_remove must leave positive reserves")
	}
	if payouts[pool.Asset0] != want0.Int64() || payouts[pool.Asset1] != want1.Int64() || newReserves[pool.Asset0] != reserves[pool.Asset0]-want0.Int64() || newReserves[pool.Asset1] != reserves[pool.Asset1]-want1.Int64() {
		return errors.New("pool_remove payout or remaining reserve mismatch")
	}
	return nil
}

// validateAMMSwap validates an atomic constant-product swap against the complete
// canonical reserve set. A swap consumes every reserve UTXO and recreates the
// reserves in the same transaction, so block validation and reorg replay derive
// exactly the same pool state without a mutable side database.
func validateAMMSwap(tx Transaction, utxos map[string]UTXO, pool AMMPoolRegistration, reserves map[string]int64, owners map[string]bool) error {
	if len(owners) != 1 || reserves[pool.Asset0] <= 0 || reserves[pool.Asset1] <= 0 {
		return errors.New("pool_swap requires a funded pool with one reserve owner")
	}
	reserveOwner := ""
	for owner := range owners {
		reserveOwner = owner
	}
	spent := map[string]int64{}
	trader := ""
	traderInputs := map[string]int64{}
	for _, in := range tx.Inputs {
		u, ok := utxos[Key(in.Previous)]
		if !ok {
			return errors.New("pool_swap input missing")
		}
		if u.Output.AMMReservePoolID == tx.AMMPoolID {
			if u.Output.Address != reserveOwner {
				return errors.New("pool_swap reserve owner mismatch")
			}
			asset := u.Output.OutputAssetID()
			if asset != pool.Asset0 && asset != pool.Asset1 {
				return errors.New("pool_swap found reserve outside pair")
			}
			spent[asset] += u.Output.Value
		} else if u.Output.AMMReservePoolID != "" {
			return errors.New("pool_swap cannot consume another pool reserve")
		} else {
			if trader == "" {
				trader = u.Output.Address
			} else if trader != u.Output.Address {
				return errors.New("pool_swap trader inputs must have one owner")
			}
			asset := u.Output.OutputAssetID()
			traderInputs[asset] += u.Output.Value
		}
	}
	if spent[pool.Asset0] != reserves[pool.Asset0] || spent[pool.Asset1] != reserves[pool.Asset1] {
		return errors.New("pool_swap must consume every reserve UTXO")
	}
	if trader == "" {
		return errors.New("pool_swap requires trader input")
	}
	newReserves := map[string]int64{}
	traderOutputs := map[string]int64{}
	for _, out := range tx.Outputs {
		asset := out.OutputAssetID()
		if out.AMMReservePoolID != "" {
			if out.AMMReservePoolID != tx.AMMPoolID || out.Address != reserveOwner || (asset != pool.Asset0 && asset != pool.Asset1) {
				return errors.New("pool_swap reserve outputs must preserve pool and reserve owner")
			}
			newReserves[asset] += out.Value
		} else {
			if out.Address != trader {
				return errors.New("pool_swap non-reserve outputs must return to trader")
			}
			traderOutputs[asset] += out.Value
		}
	}
	if newReserves[pool.Asset0] <= 0 || newReserves[pool.Asset1] <= 0 {
		return errors.New("pool_swap must leave positive reserves for both assets")
	}
	// The reserve delta identifies the exact input and output amounts. The
	// trader's change/output must reconcile to those deltas asset by asset.
	var inAsset, outAsset string
	if newReserves[pool.Asset0] > reserves[pool.Asset0] && newReserves[pool.Asset1] < reserves[pool.Asset1] {
		inAsset, outAsset = pool.Asset0, pool.Asset1
	} else if newReserves[pool.Asset1] > reserves[pool.Asset1] && newReserves[pool.Asset0] < reserves[pool.Asset0] {
		inAsset, outAsset = pool.Asset1, pool.Asset0
	} else {
		return errors.New("pool_swap must increase one reserve and decrease the other")
	}
	amountIn := newReserves[inAsset] - reserves[inAsset]
	amountOut := reserves[outAsset] - newReserves[outAsset]
	if amountIn <= 0 || amountOut <= 0 || traderInputs[inAsset] < amountIn || traderOutputs[inAsset] != traderInputs[inAsset]-amountIn || traderOutputs[outAsset] != amountOut {
		return errors.New("pool_swap trader amounts do not reconcile with reserve changes")
	}
	for asset, amount := range traderInputs {
		if asset != inAsset && amount != traderOutputs[asset] {
			return errors.New("pool_swap changes an unrelated trader asset")
		}
	}
	for asset, amount := range traderOutputs {
		if asset != inAsset && asset != outAsset && amount != traderInputs[asset] {
			return errors.New("pool_swap creates an unrelated trader asset")
		}
	}
	// floor((amountIn * (10000-fee) * reserveOut) /
	//       (reserveIn*10000 + amountIn*(10000-fee)))
	feeFactor := big.NewInt(10_000 - pool.FeeBPS)
	numerator := new(big.Int).Mul(big.NewInt(amountIn), feeFactor)
	numerator.Mul(numerator, big.NewInt(reserves[outAsset]))
	denominator := new(big.Int).Mul(big.NewInt(reserves[inAsset]), big.NewInt(10_000))
	denominator.Add(denominator, new(big.Int).Mul(big.NewInt(amountIn), feeFactor))
	want := new(big.Int).Quo(numerator, denominator)
	if !want.IsInt64() || want.Int64() != amountOut {
		return fmt.Errorf("pool_swap output mismatch: expected %s", want.String())
	}
	return nil
}

// ammFeeAccrualForSwap derives the fee from the exact reserve transition. It is
// called only after validateAMMTransition has accepted the swap.
func ammFeeAccrualForSwap(tx Transaction, utxos map[string]UTXO, pool AMMPoolRegistration) (string, int64, error) {
	reserves := map[string]int64{}
	for _, u := range utxos {
		if u.Output.AMMReservePoolID == pool.ID {
			a := u.Output.OutputAssetID()
			if reserves[a] > math.MaxInt64-u.Output.Value {
				return "", 0, errors.New("reserve overflow while accruing fee")
			}
			reserves[a] += u.Output.Value
		}
	}
	next := map[string]int64{}
	for _, out := range tx.Outputs {
		if out.AMMReservePoolID == pool.ID {
			a := out.OutputAssetID()
			if next[a] > math.MaxInt64-out.Value {
				return "", 0, errors.New("new reserve overflow while accruing fee")
			}
			next[a] += out.Value
		}
	}
	inAsset := ""
	if next[pool.Asset0] > reserves[pool.Asset0] {
		inAsset = pool.Asset0
	}
	if next[pool.Asset1] > reserves[pool.Asset1] {
		if inAsset != "" {
			return "", 0, errors.New("ambiguous swap input asset")
		}
		inAsset = pool.Asset1
	}
	if inAsset == "" {
		return "", 0, errors.New("swap input reserve delta missing")
	}
	amountIn := next[inAsset] - reserves[inAsset]
	fee := new(big.Int).Mul(big.NewInt(amountIn), big.NewInt(pool.FeeBPS))
	fee.Quo(fee, big.NewInt(10_000))
	if !fee.IsInt64() || fee.Sign() < 0 {
		return "", 0, errors.New("swap fee overflow")
	}
	return inAsset, fee.Int64(), nil
}

func ammFeeClaimKey(poolID, assetID, address string) string {
	return poolID + "|" + assetID + "|" + address
}
func lpFeeBalancesFromUTXOs(poolID string, utxos map[string]UTXO) (map[string]int64, error) {
	balances := map[string]int64{}
	for _, u := range utxos {
		if u.Output.LPTokenPoolID != poolID {
			continue
		}
		if u.Output.OutputAssetID() != LPAssetID(poolID) || u.Output.Value <= 0 || balances[u.Output.Address] > math.MaxInt64-u.Output.Value {
			return nil, errors.New("invalid canonical LP balance")
		}
		balances[u.Output.Address] += u.Output.Value
	}
	return balances, nil
}
func validateAMMFeeClaimShape(tx Transaction, utxos map[string]UTXO, pool AMMPoolRegistration) error {
	if len(tx.Inputs) != 1 || len(tx.Outputs) != 2 {
		return errors.New("fee claim requires one LP input and exactly two outputs")
	}
	u, ok := utxos[Key(tx.Inputs[0].Previous)]
	if !ok || u.Output.LPTokenPoolID != pool.ID || u.Output.OutputAssetID() != LPAssetID(pool.ID) {
		return errors.New("fee claim must spend matching LP share")
	}
	lp, fee := 0, 0
	for _, o := range tx.Outputs {
		if o.Address != u.Output.Address {
			return errors.New("claim outputs must return to LP owner")
		}
		if o.LPTokenPoolID == pool.ID && o.OutputAssetID() == LPAssetID(pool.ID) && o.Value == u.Output.Value {
			lp++
		} else if o.LPTokenPoolID == "" && o.OutputAssetID() == tx.AMMFeeAsset && o.Value > 0 {
			fee++
		} else {
			return errors.New("invalid fee claim output")
		}
	}
	if lp != 1 || fee != 1 || (tx.AMMFeeAsset != pool.Asset0 && tx.AMMFeeAsset != pool.Asset1) {
		return errors.New("claim must return LP share and pay one pool asset")
	}
	return nil
}
func validateAMMFeeClaim(tx Transaction, utxos map[string]UTXO, pool AMMPoolRegistration, claims map[string]int64) (string, int64, error) {
	if err := validateAMMFeeClaimShape(tx, utxos, pool); err != nil {
		return "", 0, err
	}
	u := utxos[Key(tx.Inputs[0].Previous)]
	amount := int64(0)
	for _, o := range tx.Outputs {
		if o.OutputAssetID() == tx.AMMFeeAsset && o.LPTokenPoolID == "" {
			amount = o.Value
		}
	}
	if amount <= 0 || claims[ammFeeClaimKey(pool.ID, tx.AMMFeeAsset, u.Output.Address)] < amount {
		return "", 0, errors.New("claim exceeds owner's accrued entitlement")
	}
	return u.Output.Address, amount, nil
}

func NewGenesis(difficulty int) *Chain {
	if difficulty < 1 || difficulty > 24 {
		difficulty = 12
	}
	reserve := Transaction{CoinbaseHeight: 0, Outputs: []TxOutput{{Value: GenesisReserve, Address: GenesisReserveAddress}}}
	reserve.RefreshID()
	g := Block{NetworkID: NetworkID, Height: 0, Timestamp: time.Unix(0, 0).Unix(), PrevHash: strings.Repeat("0", 64), Transactions: []Transaction{reserve}}
	g.Hash = blockHash(g)
	utxo := UTXO{Outpoint: Outpoint{TxID: reserve.ID, Index: 0}, Output: reserve.Outputs[0], Coinbase: false, Height: 0}
	return &Chain{Blocks: []Block{g}, UTXOs: map[string]UTXO{Key(utxo.Outpoint): utxo}, Issued: GenesisReserve, AMMPools: map[string]AMMPoolRegistration{}, Difficulty: difficulty}
}
func blockHash(b Block) string { b.Hash = ""; raw, _ := json.Marshal(b); return DoubleHash(raw) }
func HasWork(hash string, bits int) bool {
	raw, e := hex.DecodeString(hash)
	if e != nil {
		return false
	}
	for _, v := range raw {
		if bits >= 8 {
			if v != 0 {
				return false
			}
			bits -= 8
		} else {
			if bits > 0 && v>>(8-bits) != 0 {
				return false
			}
			return true
		}
	}
	return bits <= 0
}
// AddBlock retains the fail-closed default: EVM-bearing blocks require an
// explicitly configured execution validator.
func (c *Chain) AddBlock(b Block) error {
	return c.AddBlockWithEVMValidator(b, nil)
}

// AddBranchWithEVMValidator validates an entire candidate branch on an isolated BTC state
// and invokes the EVM validator once for the complete branch. This is the safe
// admission boundary for P2P sync/reorg: publishing one EVM journal generation
// per block could leave paired BTC/EVM state partially advanced if a later block
// fails. The callback must validate and durably publish the complete BTC/EVM
// branch atomically before this method replaces the in-memory BTC chain.
//
// Native-only branches do not require an EVM callback. Any branch containing an
// EVM commitment is rejected unless the callback is explicitly configured.
func (c *Chain) AddBranchWithEVMValidator(blocks []Block, validateEVM func(candidate *Chain, branch []Block) error) error {
	if c == nil || len(c.Blocks) == 0 || len(blocks) == 0 {
		return errors.New("empty canonical chain or candidate branch")
	}

	hasEVM := false
	for _, block := range blocks {
		if block.EVM != nil {
			hasEVM = true
			break
		}
	}
	if hasEVM && validateEVM == nil {
		return errors.New("EVM branch rejected: atomic branch execution is not configured")
	}

	encoded, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("clone canonical BTC state: %w", err)
	}
	candidate := new(Chain)
	if err := json.Unmarshal(encoded, candidate); err != nil {
		return fmt.Errorf("decode isolated BTC candidate: %w", err)
	}
	for _, block := range blocks {
		if err := candidate.addBlockNative(block); err != nil {
			return fmt.Errorf("candidate branch block %d rejected: %w", block.Height, err)
		}
	}

	// When configured, the callback receives every winning branch, including
	// pre-activation BTC-only branches. A paired BTC/EVM journal must advance
	// with BTC canonicality even while EVM commitments are not yet active.
	if validateEVM != nil {
		branch := append([]Block(nil), blocks...)
		if err := validateEVM(candidate, branch); err != nil {
			return fmt.Errorf("atomic canonical branch validation rejected: %w", err)
		}
	}
	*c = *candidate
	return nil
}

// AddBlockWithEVMValidator validates a block against an isolated candidate BTC
// state. If configured, the callback runs for both native-only and EVM-bearing
// blocks so paired canonical storage can track BTC before EVM activation too.
// A block carrying an EVM commitment is always rejected when no callback exists.
// The canonical Chain is replaced only after the callback succeeds.
func (c *Chain) AddBlockWithEVMValidator(b Block, validateEVM func(candidate *Chain, block Block) error) error {
	if b.EVM != nil && validateEVM == nil {
		return errors.New("EVM commitment rejected: consensus execution is not configured")
	}
	if b.EVM == nil && validateEVM == nil {
		return c.addBlockNative(b)
	}
	encoded, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("clone canonical BTC state: %w", err)
	}
	candidate := new(Chain)
	if err := json.Unmarshal(encoded, candidate); err != nil {
		return fmt.Errorf("decode isolated BTC candidate: %w", err)
	}
	if err := candidate.addBlockNative(b); err != nil {
		return err
	}
	if err := validateEVM(candidate, b); err != nil {
		return fmt.Errorf("EVM block validation rejected: %w", err)
	}
	*c = *candidate
	return nil
}

func (c *Chain) addBlockNative(b Block) error {
	if b.NetworkID != NetworkID {
		return errors.New("wrong network id")
	}
	if b.Height != uint64(len(c.Blocks)) || b.PrevHash != c.Blocks[len(c.Blocks)-1].Hash {
		return errors.New("wrong height or previous hash")
	}
	// Require a block timestamp to exceed the median of up to the previous
	// eleven blocks. This prevents peers from moving consensus time backwards.
	if b.Timestamp <= c.MedianPastTime() {
		return errors.New("block timestamp is not greater than median past time")
	}
	if b.Hash != blockHash(b) {
		return fmt.Errorf("block %d hash mismatch: stored=%s calculated=%s", b.Height, b.Hash, blockHash(b))
	}
	expectedDifficulty := c.ExpectedDifficulty(b.Height)
	if !HasWork(b.Hash, expectedDifficulty) {
		return fmt.Errorf("insufficient proof of work: expected %d leading bits", expectedDifficulty)
	}
	if len(b.Transactions) == 0 {
		return errors.New("missing coinbase")
	}
	working := make(map[string]UTXO, len(c.UTXOs))
	feeAccrued := make(map[string]int64, len(c.AMMFeeAccrued))
	for k, v := range c.AMMFeeAccrued {
		feeAccrued[k] = v
	}
	feeClaims := make(map[string]int64, len(c.AMMFeeClaims))
	for k, v := range c.AMMFeeClaims {
		feeClaims[k] = v
	}
	feeRemainder := make(map[string]int64, len(c.AMMFeeRemainder))
	for k, v := range c.AMMFeeRemainder {
		feeRemainder[k] = v
	}
	for k, v := range c.UTXOs {
		working[k] = v
	}
	coinbase := b.Transactions[0]
	if len(coinbase.Inputs) != 0 || len(coinbase.Outputs) != 1 {
		return errors.New("invalid coinbase")
	}
	// Coinbase identity and output rules are consensus-critical. Never silently
	// rewrite its ID after the block hash has already been checked.
	if coinbase.ID != txID(coinbase) || coinbase.CoinbaseHeight != b.Height {
		return errors.New("coinbase transaction id or height mismatch")
	}
	if coinbase.Outputs[0].PoolID != "" || coinbase.Outputs[0].OutputAssetID() != AssetID || coinbase.Outputs[0].Value <= 0 || !strings.HasPrefix(coinbase.Outputs[0].Address, "btc") {
		return errors.New("invalid coinbase output")
	}
	expected := Reward(b.Height)
	if expected > MaxSupply-c.Issued {
		expected = MaxSupply - c.Issued
	}
	if coinbase.Outputs[0].Value != expected || expected <= 0 {
		return errors.New("invalid coinbase reward")
	}
	seenTxIDs := map[string]bool{coinbase.ID: true}
	seenAMMPoolIDs := map[string]bool{}
	for i, tx := range b.Transactions[1:] {
		if seenTxIDs[tx.ID] {
			return fmt.Errorf("tx %d: duplicate transaction id", i)
		}
		seenTxIDs[tx.ID] = true
		if err := validateTransactionAtHeight(tx, working, b.Height); err != nil {
			return fmt.Errorf("tx %d: %w", i, err)
		}
		if err := validateLiquidityTransition(tx, working); err != nil {
			return fmt.Errorf("tx %d liquidity: %w", i, err)
		}
		if err := validateAMMTransition(tx, working, c.AMMPools); err != nil {
			return fmt.Errorf("tx %d AMM: %w", i, err)
		}
		if tx.AMMAction == "pool_fee_claim" {
			owner, amount, claimErr := validateAMMFeeClaim(tx, working, c.AMMPools[tx.AMMPoolID], feeClaims)
			if claimErr != nil {
				return fmt.Errorf("tx %d AMM fee claim: %w", i, claimErr)
			}
			feeClaims[ammFeeClaimKey(tx.AMMPoolID, tx.AMMFeeAsset, owner)] -= amount
			ledgerKey := tx.AMMPoolID + "|" + tx.AMMFeeAsset
			if feeAccrued[ledgerKey] < amount {
				return fmt.Errorf("tx %d AMM fee claim exceeds accrued ledger", i)
			}
			feeAccrued[ledgerKey] -= amount
		}
		if tx.AMMAction == "pool_swap" {
			pool := c.AMMPools[tx.AMMPoolID]
			asset, fee, feeErr := ammFeeAccrualForSwap(tx, working, pool)
			if feeErr != nil {
				return fmt.Errorf("tx %d AMM fee: %w", i, feeErr)
			}
			key := tx.AMMPoolID + "|" + asset
			if feeAccrued[key] > math.MaxInt64-fee {
				return fmt.Errorf("tx %d AMM fee liability overflow", i)
			}
			feeAccrued[key] += fee
			balances, e := lpFeeBalancesFromUTXOs(tx.AMMPoolID, working)
			if e != nil {
				return fmt.Errorf("tx %d LP fee owners: %w", i, e)
			}
			if e = accrueAMMFeeClaims(feeClaims, feeRemainder, tx.AMMPoolID, asset, fee, balances); e != nil {
				return fmt.Errorf("tx %d LP fee allocation: %w", i, e)
			}
		}
		if tx.AMMAction == "pool_create" {
			if _, exists := c.AMMPools[tx.AMMPoolID]; exists || seenAMMPoolIDs[tx.AMMPoolID] {
				return fmt.Errorf("tx %d: AMM pool id already registered in canonical state or block", i)
			}
			seenAMMPoolIDs[tx.AMMPoolID] = true
		}
		for _, in := range tx.Inputs {
			delete(working, Key(in.Previous))
		}
		for j, o := range tx.Outputs {
			op := Outpoint{tx.ID, uint32(j)}
			working[Key(op)] = UTXO{op, o, false, b.Height}
		}
	}
	cb := coinbase
	for j, o := range cb.Outputs {
		op := Outpoint{cb.ID, uint32(j)}
		working[Key(op)] = UTXO{op, o, true, b.Height}
	}
	if c.AMMPools == nil {
		c.AMMPools = make(map[string]AMMPoolRegistration)
	}
	for _, tx := range b.Transactions[1:] {
		if tx.AMMAction == "pool_create" {
			c.AMMPools[tx.AMMPoolID] = AMMPoolRegistration{ID: tx.AMMPoolID, Asset0: tx.AMMAsset0, Asset1: tx.AMMAsset1, FeeBPS: tx.AMMFeeBPS, TxID: tx.ID, Height: b.Height}
		}
	}
	c.Issued += expected
	c.AMMFeeAccrued = feeAccrued
	c.AMMFeeClaims = feeClaims
	c.AMMFeeRemainder = feeRemainder
	c.UTXOs = working
	b.Transactions[0] = cb
	c.Blocks = append(c.Blocks, b)
	return nil
}
func (c *Chain) Mine(address string, txs []Transaction) (Block, error) {
	return c.MineAt(address, txs, time.Now().Unix())
}

// MineAt mines with an explicit timestamp; useful for deterministic miners and consensus tests.
func (c *Chain) MineAt(address string, txs []Transaction, requestedTimestamp int64) (Block, error) {
	if !strings.HasPrefix(address, "btc") {
		return Block{}, errors.New("miner address must be btc address")
	}
	height := uint64(len(c.Blocks))
	reward := Reward(height)
	if reward > MaxSupply-c.Issued {
		reward = MaxSupply - c.Issued
	}
	if reward <= 0 {
		return Block{}, errors.New("supply cap reached")
	}
	cb := Transaction{CoinbaseHeight: height, Outputs: []TxOutput{{Value: reward, Address: address}}}
	cb.RefreshID()
	timestamp := requestedTimestamp
	if median := c.MedianPastTime(); timestamp <= median {
		timestamp = median + 1
	}
	b := Block{NetworkID: NetworkID, Height: height, Timestamp: timestamp, PrevHash: c.Blocks[len(c.Blocks)-1].Hash, Transactions: append([]Transaction{cb}, txs...)}
	for {
		b.Hash = blockHash(b)
		if HasWork(b.Hash, c.ExpectedDifficulty(height)) {
			break
		}
		b.Nonce++
	}
	if err := c.AddBlock(b); err != nil {
		return Block{}, err
	}
	return b, nil
}

// MedianPastTime returns the median timestamp of up to the eleven latest blocks.
func (c *Chain) MedianPastTime() int64 {
	if len(c.Blocks) == 0 {
		return 0
	}
	start := len(c.Blocks) - 11
	if start < 0 {
		start = 0
	}
	times := make([]int64, 0, len(c.Blocks)-start)
	for _, block := range c.Blocks[start:] {
		times = append(times, block.Timestamp)
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	return times[len(times)/2]
}

// ExpectedDifficulty applies a bounded, deterministic retarget every
// DifficultyInterval blocks. Difficulty is represented as required leading
// zero bits, so adjustments are logarithmic and capped at two bits per period.
// The first adjustment is delayed until two complete windows exist, avoiding
// the synthetic timestamp of the fixed genesis block.
func (c *Chain) ExpectedDifficulty(nextHeight uint64) int {
	current := c.Difficulty
	if current < 1 {
		current = 1
	}
	if current > 24 {
		current = 24
	}
	// First retarget at height 2*interval so the artificial genesis timestamp
	// never influences production difficulty. Each completed period compounds
	// from the previous period's difficulty.
	for boundary := uint64(2 * DifficultyInterval); boundary <= nextHeight; boundary += DifficultyInterval {
		end := int(boundary) - 1
		start := end - DifficultyInterval + 1
		if start < 1 || end >= len(c.Blocks) {
			break
		}
		elapsed := c.Blocks[end].Timestamp - c.Blocks[start].Timestamp
		target := int64(DifficultyInterval-1) * TargetBlockSeconds
		if elapsed < 1 {
			elapsed = 1
		}
		if elapsed < target/4 {
			elapsed = target / 4
		}
		if elapsed > target*4 {
			elapsed = target * 4
		}
		delta := int(math.Round(math.Log2(float64(target) / float64(elapsed))))
		if delta > 2 {
			delta = 2
		}
		if delta < -2 {
			delta = -2
		}
		current += delta
		if current < 1 {
			current = 1
		}
		if current > 24 {
			current = 24
		}
	}
	return current
}

// BlockWork returns the conventional work estimate for a leading-zero-bit
// target. It is an integer approximation suitable for comparing this chain's
// discrete target representation.
func BlockWork(bits int) *big.Int {
	if bits < 0 {
		bits = 0
	}
	if bits > 255 {
		bits = 255
	}
	return new(big.Int).Lsh(big.NewInt(1), uint(bits))
}

// ChainWork sums per-block work using the difficulty applicable at each height.
func (c *Chain) ChainWork() *big.Int {
	total := new(big.Int)
	for h := 1; h < len(c.Blocks); h++ {
		total.Add(total, BlockWork(c.ExpectedDifficulty(uint64(h))))
	}
	return total
}

// ValidateTransaction checks both ordinary UTXO authorization and native-liquidity rules.
func validateTransactionAtHeight(tx Transaction, utxos map[string]UTXO, spendHeight uint64) error {
	if err := tx.Validate(utxos); err != nil {
		return err
	}
	for _, in := range tx.Inputs {
		u := utxos[Key(in.Previous)]
		if u.Coinbase && (spendHeight < u.Height || spendHeight-u.Height < CoinbaseMaturity) {
			return fmt.Errorf("immature coinbase: created at height %d, spend requires %d confirmations", u.Height, CoinbaseMaturity)
		}
	}
	if err := validateLiquidityTransition(tx, utxos); err != nil {
		return err
	}
	return nil
}

func (c *Chain) ValidateTransaction(tx Transaction) error {
	if err := validateTransactionAtHeight(tx, c.UTXOs, uint64(len(c.Blocks))); err != nil {
		return err
	}
	return validateAMMTransition(tx, c.UTXOs, c.AMMPools)
}

func (c *Chain) Balance(address string) int64 {
	return c.AssetBalance(address, AssetID)
}

// AssetBalance returns confirmed UTXO value for one exact asset identifier.
func (c *Chain) AssetBalance(address, assetID string) int64 {
	if assetID == "" {
		assetID = AssetID
	}
	var total int64
	for _, u := range c.UTXOs {
		if u.Output.Address == address && u.Output.OutputAssetID() == assetID {
			if total > math.MaxInt64-u.Output.Value {
				return math.MaxInt64
			}
			total += u.Output.Value
		}
	}
	return total
}

// FindAssetUTXOs returns only spendable candidates of the requested asset.
func (c *Chain) FindAssetUTXOs(address, assetID string) []UTXO {
	if assetID == "" {
		assetID = AssetID
	}
	out := make([]UTXO, 0)
	for _, u := range c.FindUTXOs(address) {
		if u.Output.OutputAssetID() == assetID {
			out = append(out, u)
		}
	}
	return out
}

// SpendableBalance excludes coinbase outputs that have not reached consensus maturity.
func (c *Chain) SpendableBalance(address string) int64 {
	var n int64
	nextHeight := uint64(len(c.Blocks))
	for _, u := range c.UTXOs {
		if u.Output.Address != address || u.Output.OutputAssetID() != AssetID {
			continue
		}
		if u.Coinbase && (nextHeight < u.Height || nextHeight-u.Height < CoinbaseMaturity) {
			continue
		}
		n += u.Output.Value
	}
	return n
}
func (c *Chain) FindUTXOs(address string) []UTXO {
	out := []UTXO{}
	for _, u := range c.UTXOs {
		if u.Output.Address == address {
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return Key(out[i].Outpoint) < Key(out[j].Outpoint) })
	return out
}

// LiquidityPool is a deterministic view over native BTC reserve UTXOs.
// It deliberately reports no synthetic price or tokenized LP supply.
type LiquidityPool struct {
	PoolID      string `json:"pool_id"`
	Asset       string `json:"asset"`
	Reserve     int64  `json:"reserve_satoshi"`
	UTXOCount   int    `json:"utxo_count"`
	OutputCount int    `json:"output_count"`
}

// LiquidityPools derives per-pool native BTC reserves from live UTXOs.
func (c *Chain) LiquidityPools() []LiquidityPool {
	byID := map[string]*LiquidityPool{}
	for _, u := range c.UTXOs {
		id := u.Output.PoolID
		if id == "" {
			continue
		}
		p := byID[id]
		if p == nil {
			p = &LiquidityPool{PoolID: id, Asset: Symbol}
			byID[id] = p
		}
		p.Reserve += u.Output.Value
		p.UTXOCount++
		p.OutputCount++
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]LiquidityPool, 0, len(ids))
	for _, id := range ids {
		out = append(out, *byID[id])
	}
	return out
}

// LiquidityOwner is an auditable address-level view of reserve ownership.
// It is not a transferable LP token or a claim on swap fees.
type LiquidityOwner struct {
	Address   string `json:"address"`
	Reserve   int64  `json:"reserve_satoshi"`
	UTXOCount int    `json:"utxo_count"`
}

// LiquidityOwners aggregates live reserve UTXOs by their consensus-committed owner.
func (c *Chain) LiquidityOwners(poolID string) []LiquidityOwner {
	byAddress := map[string]*LiquidityOwner{}
	for _, u := range c.UTXOs {
		if u.Output.PoolID != poolID {
			continue
		}
		o := byAddress[u.Output.Address]
		if o == nil {
			o = &LiquidityOwner{Address: u.Output.Address}
			byAddress[u.Output.Address] = o
		}
		o.Reserve += u.Output.Value
		o.UTXOCount++
	}
	addresses := make([]string, 0, len(byAddress))
	for address := range byAddress {
		addresses = append(addresses, address)
	}
	sort.Strings(addresses)
	out := make([]LiquidityOwner, 0, len(addresses))
	for _, address := range addresses {
		out = append(out, *byAddress[address])
	}
	return out
}

// LiquidityPosition is a deterministic, non-transferable proportional view of
// an owner's currently locked native BTC reserve. ShareUnits uses 8 decimal
// places (Unit == 100,000,000). These are NOT LP tokens and confer no swap-fee
// entitlement; they are derived from live reserve UTXOs only.
type LiquidityPosition struct {
	Address    string `json:"address"`
	Reserve    int64  `json:"reserve_satoshi"`
	ShareUnits int64  `json:"share_units"`
	ShareScale int64  `json:"share_scale"`
	UTXOCount  int    `json:"utxo_count"`
}

// LiquidityPositions computes exact-to-1e-8 proportional ownership units.
// Integer division rounds down; the unallocated remainder is not assigned.
func (c *Chain) LiquidityPositions(poolID string) []LiquidityPosition {
	owners := c.LiquidityOwners(poolID)
	var total int64
	for _, owner := range owners {
		if owner.Reserve > 0 && total <= math.MaxInt64-owner.Reserve {
			total += owner.Reserve
		}
	}
	if total <= 0 {
		return []LiquidityPosition{}
	}
	out := make([]LiquidityPosition, 0, len(owners))
	for _, owner := range owners {
		n := new(big.Int).Mul(big.NewInt(owner.Reserve), big.NewInt(Unit))
		n.Quo(n, big.NewInt(total))
		out = append(out, LiquidityPosition{Address: owner.Address, Reserve: owner.Reserve, ShareUnits: n.Int64(), ShareScale: Unit, UTXOCount: owner.UTXOCount})
	}
	return out
}

// LiquidityReserves is retained as a compact map API for existing clients.
func (c *Chain) LiquidityReserves() map[string]int64 {
	out := map[string]int64{}
	for _, p := range c.LiquidityPools() {
		out[p.PoolID] = p.Reserve
	}
	return out
}

// LiquidityUTXOs returns the exact live reserve outputs backing a pool.
func (c *Chain) LiquidityUTXOs(poolID string) []UTXO {
	out := []UTXO{}
	for _, u := range c.UTXOs {
		if u.Output.PoolID == poolID {
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return Key(out[i].Outpoint) < Key(out[j].Outpoint) })
	return out
}

// LPSharesBalance returns the confirmed LP share balance for an address and pool.
// It is derived exclusively from canonical UTXOs; pending mempool outputs are excluded.
func (c *Chain) LPSharesBalance(address, poolID string) int64 {
	if _, ok := c.AMMPools[poolID]; !ok {
		return 0
	}
	var total int64
	for _, u := range c.UTXOs {
		if u.Output.Address == address && u.Output.LPTokenPoolID == poolID && u.Output.OutputAssetID() == LPAssetID(poolID) && u.Output.Value > 0 && total <= math.MaxInt64-u.Output.Value {
			total += u.Output.Value
		}
	}
	return total
}

// AMMLPPosition reports one holder's pro-rata claim on a canonical pool.
// Amounts are integer floor estimates in each reserve asset's base units;
// they are informational and do not themselves authorize a withdrawal.
type AMMLPPosition struct {
	PoolID      string `json:"pool_id"`
	Address     string `json:"address"`
	Shares      int64  `json:"shares_base_units"`
	TotalSupply int64  `json:"total_supply_base_units"`
	ClaimAsset0 int64  `json:"claim_asset0_base_units"`
	ClaimAsset1 int64  `json:"claim_asset1_base_units"`
}

// AMMLPPositionChecked derives a holder's share and pro-rata reserve claim from
// canonical UTXOs. Swap fees retained in reserves are reflected automatically
// in these claims; this protocol version does not create separately claimable
// fee rewards or distribute fee UTXOs.
func (c *Chain) AMMLPPositionChecked(address, poolID string) (AMMLPPosition, error) {
	position := AMMLPPosition{PoolID: poolID, Address: address}
	if _, ok := c.AMMPools[poolID]; !ok {
		return position, errors.New("AMM pool is not registered")
	}
	views, err := c.AMMReservesChecked()
	if err != nil {
		return position, err
	}
	var view *AMMReserveView
	for i := range views {
		if views[i].PoolID == poolID {
			view = &views[i]
			break
		}
	}
	if view == nil || view.LPSupply <= 0 || view.Reserve0 <= 0 || view.Reserve1 <= 0 {
		return position, errors.New("AMM pool has no valid funded LP state")
	}
	position.TotalSupply = view.LPSupply
	for _, u := range c.UTXOs {
		if u.Output.Address == address && u.Output.LPTokenPoolID == poolID {
			if position.Shares > math.MaxInt64-u.Output.Value {
				return AMMLPPosition{}, errors.New("LP holder balance overflow")
			}
			position.Shares += u.Output.Value
		}
	}
	if position.Shares == 0 {
		return position, nil
	}
	claim0 := new(big.Int).Mul(big.NewInt(view.Reserve0), big.NewInt(position.Shares))
	claim0.Quo(claim0, big.NewInt(view.LPSupply))
	claim1 := new(big.Int).Mul(big.NewInt(view.Reserve1), big.NewInt(position.Shares))
	claim1.Quo(claim1, big.NewInt(view.LPSupply))
	if !claim0.IsInt64() || !claim1.IsInt64() {
		return AMMLPPosition{}, errors.New("LP reserve claim overflow")
	}
	position.ClaimAsset0, position.ClaimAsset1 = claim0.Int64(), claim1.Int64()
	return position, nil
}

// AMMReserveView is derived directly from canonical tagged UTXOs; it is not
// populated from the separate in-memory AMM development engine.
type AMMReserveView struct {
	PoolID      string `json:"pool_id"`
	Asset0      string `json:"asset0"`
	Asset1      string `json:"asset1"`
	Reserve0    int64  `json:"reserve0_base_units"`
	Reserve1    int64  `json:"reserve1_base_units"`
	UTXOCount   int    `json:"utxo_count"`
	LPSupply    int64  `json:"lp_supply_base_units"`
	LPUTXOCount int    `json:"lp_utxo_count"`
}

// AMMReservesChecked derives reserve totals from canonical UTXOs and rejects
// inconsistent registry/tag state or integer overflow. RPC and wallet layers
// should prefer this checked form over silently displaying partial totals.
func (c *Chain) AMMReservesChecked() ([]AMMReserveView, error) {
	views := make(map[string]*AMMReserveView, len(c.AMMPools))
	for id, p := range c.AMMPools {
		if id == "" || p.ID != id || !validAssetID(p.Asset0) || !validAssetID(p.Asset1) || p.Asset0 >= p.Asset1 {
			return nil, fmt.Errorf("invalid canonical AMM pool registration %q", id)
		}
		views[id] = &AMMReserveView{PoolID: id, Asset0: p.Asset0, Asset1: p.Asset1}
	}
	for _, u := range c.UTXOs {
		if lpID := u.Output.LPTokenPoolID; lpID != "" {
			v := views[lpID]
			if v == nil || u.Output.OutputAssetID() != LPAssetID(lpID) || u.Output.Value <= 0 || v.LPSupply > math.MaxInt64-u.Output.Value {
				return nil, fmt.Errorf("invalid or orphan LP token UTXO for pool %q", lpID)
			}
			v.LPSupply += u.Output.Value
			v.LPUTXOCount++
		}
		id := u.Output.AMMReservePoolID
		if id == "" {
			continue
		}
		v := views[id]
		if v == nil {
			return nil, fmt.Errorf("UTXO references unregistered AMM pool %q", id)
		}
		asset := u.Output.OutputAssetID()
		if asset == v.Asset0 {
			if u.Output.Value <= 0 || v.Reserve0 > math.MaxInt64-u.Output.Value {
				return nil, fmt.Errorf("invalid or overflowing reserve0 for pool %q", id)
			}
			v.Reserve0 += u.Output.Value
		} else if asset == v.Asset1 {
			if u.Output.Value <= 0 || v.Reserve1 > math.MaxInt64-u.Output.Value {
				return nil, fmt.Errorf("invalid or overflowing reserve1 for pool %q", id)
			}
			v.Reserve1 += u.Output.Value
		} else {
			return nil, fmt.Errorf("pool %q contains reserve for unregistered asset %q", id, asset)
		}
		v.UTXOCount++
	}
	ids := make([]string, 0, len(views))
	for id := range views {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]AMMReserveView, 0, len(ids))
	for _, id := range ids {
		out = append(out, *views[id])
	}
	return out, nil
}

// AMMReserves is retained for source compatibility. New consensus-facing
// callers should use AMMReservesChecked so corrupt state cannot look like zero.
func (c *Chain) AMMReserves() []AMMReserveView {
	views, err := c.AMMReservesChecked()
	if err != nil {
		return nil
	}
	return views
}
