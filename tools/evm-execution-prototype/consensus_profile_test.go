package execution

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validConsensusProfileFixture() ConsensusProfile {
	activation := uint64(500)
	return ConsensusProfile{
		Version: 1,
		NetworkID: "btc-mainnet-v10",
		ChainID: ProductionChainID,
		ActivationHeight: &activation,
		GenesisStateRoot: "0x" + strings.Repeat("1", 64),
		GasLimit: 8_000_000,
		Coinbase: "0x1000000000000000000000000000000000000001",
		Difficulty: "0",
		BaseFee: "0",
		BlobBaseFee: "0",
		BlockHashWindow: 256,
		RequireCanonicalBTCBlockHash: true,
		Forks: []ForkActivation{
			{Name: "berlin", Height: 500},
			{Name: "london", Height: 700},
		},
	}
}

func TestConsensusProfileRequiresEveryProductionInputExplicitly(t *testing.T) {
	p := validConsensusProfileFixture()
	if err := p.Validate(); err != nil {
		t.Fatalf("complete test fixture rejected: %v", err)
	}
	cases := []func(*ConsensusProfile){
		func(p *ConsensusProfile) { p.ActivationHeight = nil },
		func(p *ConsensusProfile) { p.ChainID = "" },
		func(p *ConsensusProfile) { p.ChainID = "1337" },
		func(p *ConsensusProfile) { p.ChainID = "5166209612270028404" },
		func(p *ConsensusProfile) { p.ChainID = "01337" },
		func(p *ConsensusProfile) { p.ChainID = "1" + strings.Repeat("0", 78) },
		func(p *ConsensusProfile) { p.GasLimit = 0 },
		func(p *ConsensusProfile) { p.Coinbase = "" },
		func(p *ConsensusProfile) { p.BaseFee = "-1" },
		func(p *ConsensusProfile) { p.BlockHashWindow = 0 },
		func(p *ConsensusProfile) { p.RequireCanonicalBTCBlockHash = false },
		func(p *ConsensusProfile) { p.Forks = nil },
	}
	for i, mutate := range cases {
		candidate := validConsensusProfileFixture()
		mutate(&candidate)
		if err := candidate.Validate(); !errors.Is(err, ErrInvalidConsensusProfile) {
			t.Errorf("case %d: got %v, want ErrInvalidConsensusProfile", i, err)
		}
	}
}

func TestConsensusProfileRequiresUniqueOrderedForkSchedule(t *testing.T) {
	cases := [][]ForkActivation{
		{{Name: "london", Height: 700}, {Name: "berlin", Height: 500}},
		{{Name: "berlin", Height: 500}, {Name: "berlin", Height: 700}},
		{{Name: "before-activation", Height: 499}},
		{{Name: "", Height: 500}},
	}
	for i, forks := range cases {
		p := validConsensusProfileFixture()
		p.Forks = forks
		if err := p.Validate(); !errors.Is(err, ErrInvalidConsensusProfile) {
			t.Errorf("case %d: got %v, want ErrInvalidConsensusProfile", i, err)
		}
	}
}

func TestConsensusProfileFingerprintIsStableAndRejectsInvalidProfile(t *testing.T) {
	p := validConsensusProfileFixture()
	first, err := p.Fingerprint()
	if err != nil { t.Fatal(err) }
	second, err := p.Fingerprint()
	if err != nil { t.Fatal(err) }
	if first != second || len(first) != 64 {
		t.Fatal("profile fingerprint is not stable SHA-256")
	}
	p.ChainID = ""
	if _, err := p.Fingerprint(); !errors.Is(err, ErrInvalidConsensusProfile) {
		t.Fatalf("invalid profile fingerprint error = %v", err)
	}
}


func TestLoadConsensusProfileRejectsMissingUnknownAndTrailingData(t *testing.T) {
	valid := validConsensusProfileFixture()
	encoded, err := json.Marshal(valid)
	if err != nil { t.Fatal(err) }
	path := filepath.Join(t.TempDir(), "evm-consensus.json")

	if _, _, err := LoadConsensusProfile(path); err == nil {
		t.Fatal("missing profile file was accepted")
	}
	if err := os.WriteFile(path, make([]byte, MaxConsensusProfileBytes+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadConsensusProfile(path); !errors.Is(err, ErrInvalidConsensusProfile) {
		t.Fatalf("oversized profile error = %v, want ErrInvalidConsensusProfile", err)
	}
	unknown := strings.TrimSuffix(string(encoded), "}") + `,"unexpected":true}`
	trailing := string(encoded) + ` {}`
	cases := []struct{name, data string}{
		{name: "unknown field", data: unknown},
		{name: "trailing JSON", data: trailing},
		{name: "empty document", data: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil { t.Fatal(err) }
			if _, _, err := LoadConsensusProfile(path); err == nil {
				t.Fatal("invalid profile document was accepted")
			}
		})
	}
}

func TestLoadConsensusProfileReturnsValidatedFingerprint(t *testing.T) {
	valid := validConsensusProfileFixture()
	encoded, err := json.Marshal(valid)
	if err != nil { t.Fatal(err) }
	path := filepath.Join(t.TempDir(), "evm-consensus.json")
	if err := os.WriteFile(path, encoded, 0600); err != nil { t.Fatal(err) }

	loaded, fingerprint, err := LoadConsensusProfile(path)
	if err != nil { t.Fatal(err) }
	expected, err := valid.Fingerprint()
	if err != nil { t.Fatal(err) }
	if fingerprint != expected || loaded.ChainID != ProductionChainID {
		t.Fatal("loaded profile or fingerprint differs from validated input")
	}
}
