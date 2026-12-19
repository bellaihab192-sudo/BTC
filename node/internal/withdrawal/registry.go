package withdrawal

import (
	"errors"
	"regexp"
	"strings"
)

type Network struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Asset               string `json:"asset"`
	AddressFormat       string `json:"address_format"`
	RequiresDestination bool   `json:"requires_destination_tag"`
	ExecutionEnabled    bool   `json:"execution_enabled"`
	Reason              string `json:"reason,omitempty"`
}

type Request struct {
	Exchange           string `json:"exchange"`
	NetworkID          string `json:"network_id"`
	Asset              string `json:"asset"`
	Address            string `json:"address"`
	AmountBaseUnits    int64  `json:"amount_base_units"`
	DestinationTag     string `json:"destination_tag,omitempty"`
	IdempotencyKey     string `json:"idempotency_key"`
}

var networks = []Network{
	{ID: "btc-native-v31", Name: "BTC Native V31", Asset: "BTC", AddressFormat: "btc + 64 lowercase hex", ExecutionEnabled: false, Reason: "Native-chain withdrawal requires a configured, audited signing and custody adapter; no external exchange deposit is implied."},
	{ID: "bitcoin-mainnet", Name: "Bitcoin Mainnet", Asset: "BTC", AddressFormat: "Bitcoin mainnet address", ExecutionEnabled: false, Reason: "The existing endpoint only broadcasts externally signed raw transactions; this service does not create or sign Bitcoin transactions."},
	{ID: "ethereum-mainnet", Name: "Ethereum Mainnet", Asset: "ETH", AddressFormat: "EVM 0x address", ExecutionEnabled: false, Reason: "Geth integration is not yet an enabled external withdrawal signer/broadcaster."},
	{ID: "bnb-smart-chain", Name: "BNB Smart Chain", Asset: "BNB", AddressFormat: "EVM 0x address", ExecutionEnabled: false, Reason: "No verified BSC RPC, signer, or withdrawal adapter is configured."},
}

func Networks() []Network { out := make([]Network, len(networks)); copy(out, networks); return out }

func Validate(r Request) error {
	r.Exchange = strings.TrimSpace(r.Exchange)
	r.NetworkID = strings.TrimSpace(r.NetworkID)
	r.Asset = strings.ToUpper(strings.TrimSpace(r.Asset))
	r.Address = strings.TrimSpace(r.Address)
	r.IdempotencyKey = strings.TrimSpace(r.IdempotencyKey)
	if r.Exchange == "" { return errors.New("exchange is required") }
	if r.IdempotencyKey == "" { return errors.New("idempotency_key is required") }
	if r.AmountBaseUnits <= 0 { return errors.New("amount_base_units must be positive") }
	var n *Network
	for i := range networks { if networks[i].ID == r.NetworkID { n = &networks[i]; break } }
	if n == nil { return errors.New("unsupported network_id") }
	if r.Asset != n.Asset { return errors.New("asset does not match selected network") }
	switch n.ID {
	case "btc-native-v31":
		if !regexp.MustCompile(`^btc[0-9a-f]{64}$`).MatchString(r.Address) { return errors.New("address does not match BTC Native V31 format") }
	case "bitcoin-mainnet":
		if !validBitcoinMainnetSyntax(r.Address) { return errors.New("address does not match Bitcoin Mainnet address syntax") }
	case "ethereum-mainnet", "bnb-smart-chain":
		if !regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`).MatchString(r.Address) { return errors.New("address does not match EVM address syntax") }
	}
	if n.RequiresDestination && r.DestinationTag == "" { return errors.New("destination_tag is required for selected network") }
	return nil
}

func validBitcoinMainnetSyntax(a string) bool {
	if regexp.MustCompile(`^[13][a-km-zA-HJ-NP-Z1-9]{25,34}$`).MatchString(a) { return true }
	if strings.HasPrefix(strings.ToLower(a), "bc1") && len(a) >= 14 && len(a) <= 90 {
		return regexp.MustCompile(`^bc1[ac-hj-np-z02-9]{11,87}$`).MatchString(strings.ToLower(a))
	}
	return false
}
