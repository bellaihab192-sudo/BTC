package p2p

import (
	"testing"

	"bitcoin-core-v3/internal/core"
)

func TestPublishCanonicalChainCopiesAllConsensusState(t *testing.T) {
	source := &core.Chain{
		Blocks: []core.Block{{Hash: "canonical-tip"}},
		UTXOs: map[string]core.UTXO{
			"tx:0": {Outpoint: core.Outpoint{TxID: "tx", Index: 0}, Output: core.TxOutput{Value: 7, Address: "btc-owner"}},
		},
		AMMPools: map[string]core.AMMPoolRegistration{
			"pool-a": {ID: "pool-a", Asset0: "btc:native", Asset1: "token:one", FeeBPS: 30, TxID: "create", Height: 1},
		},
		AMMFeeAccrued:  map[string]int64{"pool-a|btc:native": 11},
		AMMFeeClaims:   map[string]int64{"pool-a|btc:native|btc-owner": 5},
		AMMFeeRemainder: map[string]int64{"pool-a|btc:native": 3},
		Issued: 99,
		Difficulty: 12,
	}
	destination := &core.Chain{}
	publishCanonicalChain(destination, source)

	if len(destination.Blocks) != 1 || destination.Blocks[0].Hash != "canonical-tip" {
		t.Fatal("canonical blocks were not copied")
	}
	if destination.UTXOs["tx:0"].Output.Value != 7 {
		t.Fatal("canonical UTXO set was not copied")
	}
	if got := destination.AMMPools["pool-a"]; got.ID != "pool-a" || got.FeeBPS != 30 {
		t.Fatal("AMM pool registry was not copied")
	}
	if destination.AMMFeeAccrued["pool-a|btc:native"] != 11 ||
		destination.AMMFeeClaims["pool-a|btc:native|btc-owner"] != 5 ||
		destination.AMMFeeRemainder["pool-a|btc:native"] != 3 {
		t.Fatal("AMM fee accounting state was not copied")
	}
	if destination.Issued != 99 || destination.Difficulty != 12 {
		t.Fatal("supply or difficulty metadata was not copied")
	}

	// Mutating the candidate after publication must not mutate canonical maps.
	source.UTXOs["tx:0"] = core.UTXO{}
	source.AMMPools["pool-a"] = core.AMMPoolRegistration{}
	source.AMMFeeAccrued["pool-a|btc:native"] = 0
	source.AMMFeeClaims["pool-a|btc:native|btc-owner"] = 0
	source.AMMFeeRemainder["pool-a|btc:native"] = 0
	if destination.UTXOs["tx:0"].Output.Value != 7 ||
		destination.AMMPools["pool-a"].FeeBPS != 30 ||
		destination.AMMFeeAccrued["pool-a|btc:native"] != 11 ||
		destination.AMMFeeClaims["pool-a|btc:native|btc-owner"] != 5 ||
		destination.AMMFeeRemainder["pool-a|btc:native"] != 3 {
		t.Fatal("published canonical state aliases candidate maps")
	}
}
