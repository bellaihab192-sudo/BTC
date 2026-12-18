package execution

import (
	"math/big"
	"testing"
)

func TestBuildGethChainConfigUsesPinnedProfileRules(t *testing.T) {
	profile := validConsensusProfileFixture()
	config, err := BuildGethChainConfig(profile)
	if err != nil {
		t.Fatal(err)
	}
	wantID, ok := new(big.Int).SetString(ProductionChainID, 10)
	if !ok || config.ChainID.Cmp(wantID) != 0 {
		t.Fatalf("Geth ChainID = %v, want %s", config.ChainID, ProductionChainID)
	}
	height := new(big.Int).SetUint64(*profile.ActivationHeight)
	for name, got := range map[string]*big.Int{
		"Homestead": config.HomesteadBlock,
		"EIP150": config.EIP150Block,
		"EIP155": config.EIP155Block,
		"EIP158": config.EIP158Block,
		"Byzantium": config.ByzantiumBlock,
		"Constantinople": config.ConstantinopleBlock,
		"Petersburg": config.PetersburgBlock,
		"Istanbul": config.IstanbulBlock,
		"Berlin": config.BerlinBlock,
		"London": config.LondonBlock,
	} {
		if got == nil || got.Cmp(height) != 0 {
			t.Errorf("%s activation = %v, want %s", name, got, height)
		}
	}
	if config.ShanghaiTime != nil || config.CancunTime != nil {
		t.Fatal("profile v1 unexpectedly enabled timestamp-based Ethereum forks")
	}
}

func TestBuildGethChainConfigRejectsUnpinnedProfile(t *testing.T) {
	profile := validConsensusProfileFixture()
	profile.ActivationHeight = nil
	if _, err := BuildGethChainConfig(profile); err == nil {
		t.Fatal("un-pinned EVM activation profile was accepted")
	}
}
