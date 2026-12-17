package execution

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"errors"
	"math/big"
	"os"
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

var ErrInvalidConsensusProfile = errors.New("incomplete or invalid EVM consensus profile")

const (
	MaxConsensusProfileBytes = 1 << 20
	ProductionChainID = "5166209612270028405"
	ProductionNetworkID = "btc-mainnet-candidate-v8"
)

// ForkActivation is one explicitly selected EVM hard-fork activation height.
// Entries are ordered by height, then by name for deterministic serialization.
type ForkActivation struct {
	Name   string `json:"name"`
	Height uint64 `json:"height"`
}

// ConsensusProfile is the complete, explicit input needed before an EVM
// execution profile can be considered eligible for consensus wiring.
// It has no defaults and is not a production network configuration by itself.
type ConsensusProfile struct {
	Version                     uint32           `json:"version"`
	NetworkID                   string           `json:"network_id"`
	ChainID                     string           `json:"chain_id"`
	ActivationHeight            *uint64          `json:"activation_height"`
	GenesisStateRoot            string           `json:"genesis_state_root"`
	GasLimit                    uint64           `json:"gas_limit"`
	Coinbase                    string           `json:"coinbase"`
	Difficulty                  string           `json:"difficulty"`
	BaseFee                     string           `json:"base_fee"`
	BlobBaseFee                 string           `json:"blob_base_fee"`
	BlockHashWindow             uint64           `json:"block_hash_window"`
	RequireCanonicalBTCBlockHash bool            `json:"require_canonical_btc_block_hash"`
	Forks                       []ForkActivation `json:"forks"`
}

func canonicalUnsignedDecimal(value string, allowZero bool) bool {
	if value == "" || (len(value) > 1 && value[0] == '0') {
		return false
	}
	n, ok := new(big.Int).SetString(value, 10)
	return ok && n.Sign() >= 0 && (allowZero || n.Sign() > 0) && n.String() == value
}

func canonicalUnsignedDecimalWithinBits(value string, allowZero bool, maxBits int) bool {
	if !canonicalUnsignedDecimal(value, allowZero) {
		return false
	}
	n, _ := new(big.Int).SetString(value, 10)
	return maxBits > 0 && n.BitLen() <= maxBits
}

func validHexBytes(value string, size int) bool {
	value = strings.TrimPrefix(value, "0x")
	if len(value) != size*2 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// Validate rejects absent or ambiguous consensus inputs; it never supplies
// production Chain IDs, activation heights, fee rules, or fork activations.
func (p ConsensusProfile) Validate() error {
	if p.Version != 1 || p.NetworkID != ProductionNetworkID ||
		!canonicalUnsignedDecimalWithinBits(p.ChainID, false, 256) || p.ChainID != ProductionChainID || p.ActivationHeight == nil ||
		!validHexBytes(p.GenesisStateRoot, 32) || p.GasLimit == 0 ||
		!common.IsHexAddress(p.Coinbase) || !canonicalUnsignedDecimal(p.Difficulty, true) ||
		!canonicalUnsignedDecimal(p.BaseFee, true) || !canonicalUnsignedDecimal(p.BlobBaseFee, true) ||
		p.BlockHashWindow == 0 || !p.RequireCanonicalBTCBlockHash || len(p.Forks) == 0 {
		return ErrInvalidConsensusProfile
	}

	seen := make(map[string]struct{}, len(p.Forks))
	for i, fork := range p.Forks {
		if fork.Name == "" || strings.TrimSpace(fork.Name) != fork.Name || fork.Height < *p.ActivationHeight {
			return ErrInvalidConsensusProfile
		}
		if _, exists := seen[fork.Name]; exists {
			return ErrInvalidConsensusProfile
		}
		seen[fork.Name] = struct{}{}
		if i > 0 {
			prev := p.Forks[i-1]
			if fork.Height < prev.Height || (fork.Height == prev.Height && fork.Name <= prev.Name) {
				return ErrInvalidConsensusProfile
			}
		}
	}
	return nil
}

// Fingerprint returns a stable digest only for a fully validated profile.
func (p ConsensusProfile) Fingerprint() (string, error) {
	if err := p.Validate(); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}


// LoadConsensusProfile reads an explicitly provisioned profile. Unknown fields,
// missing fields, trailing JSON values, and invalid profiles are all rejected.
func LoadConsensusProfile(path string) (ConsensusProfile, string, error) {
	var profile ConsensusProfile
	file, err := os.Open(path)
	if err != nil {
		return profile, "", err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, MaxConsensusProfileBytes+1))
	closeErr := file.Close()
	if readErr != nil {
		return ConsensusProfile{}, "", readErr
	}
	if closeErr != nil {
		return ConsensusProfile{}, "", closeErr
	}
	if len(data) == 0 || len(data) > MaxConsensusProfileBytes {
		return ConsensusProfile{}, "", errors.Join(ErrInvalidConsensusProfile, errors.New("consensus profile size is empty or exceeds 1 MiB"))
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&profile); err != nil {
		return ConsensusProfile{}, "", errors.Join(ErrInvalidConsensusProfile, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("multiple JSON values in consensus profile")
		}
		return ConsensusProfile{}, "", errors.Join(ErrInvalidConsensusProfile, err)
	}
	fingerprint, err := profile.Fingerprint()
	if err != nil {
		return ConsensusProfile{}, "", err
	}
	return profile, fingerprint, nil
}
