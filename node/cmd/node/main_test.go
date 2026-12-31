package main

import (
	"testing"

	"bitcoin-core-v3/internal/core"
	"bitcoin-core-v3/internal/p2p"
)

func TestV31CanonicalGenesisMatchesDeterministicConsensus(t *testing.T) {
	genesis := core.NewGenesis(12).Blocks[0].Hash
	if genesis != canonicalV31GenesisHash {
		t.Fatalf("deterministic V31 genesis mismatch: got %s want %s", genesis, canonicalV31GenesisHash)
	}
	if core.NetworkID != canonicalV31NetworkID {
		t.Fatalf("V31 network ID mismatch: got %s want %s", core.NetworkID, canonicalV31NetworkID)
	}
}

func TestNetworkStatusRequiresPinnedV31IdentityAndSynchronizedPeer(t *testing.T) {
	ready := p2p.Status{
		GenesisHash: canonicalV31GenesisHash,
		TipHash: "canonical-tip",
		ActivePeerCount: 1,
		SynchronizedPeerCount: 1,
	}
	if got := networkStatusForNode(canonicalV31NetworkID, ready, canonicalV31GenesisHash); got != "mainnet_active" {
		t.Fatalf("matching V31 identity and synchronized peer should activate Mainnet, got %q", got)
	}
	if got := networkStatusForNode("btc-mainnet-v31", ready, canonicalV31GenesisHash); got != "mainnet_verification_required" {
		t.Fatalf("wrong chain ID must remain gated, got %q", got)
	}
	if got := networkStatusForNode(canonicalV31NetworkID, ready, "wrong-genesis"); got != "mainnet_verification_required" {
		t.Fatalf("mismatched generated genesis must remain gated, got %q", got)
	}
	if got := networkStatusForNode(canonicalV31NetworkID, p2p.Status{GenesisHash: "wrong-genesis", TipHash: "canonical-tip", ActivePeerCount: 1, SynchronizedPeerCount: 1}, canonicalV31GenesisHash); got != "mainnet_verification_required" {
		t.Fatalf("wrong running-chain genesis must remain gated, got %q", got)
	}
}
func TestNetworkStatusRejectsMissingTipOrSynchronizedPeer(t *testing.T) {
	base := p2p.Status{
		GenesisHash: canonicalV31GenesisHash,
		TipHash: "canonical-tip",
		ActivePeerCount: 1,
		SynchronizedPeerCount: 1,
	}
	cases := []struct {
		name string
		mutate func(*p2p.Status)
	}{
		{name: "missing tip", mutate: func(s *p2p.Status) { s.TipHash = "" }},
		{name: "no active peer", mutate: func(s *p2p.Status) { s.ActivePeerCount = 0 }},
		{name: "no synchronized peer", mutate: func(s *p2p.Status) { s.SynchronizedPeerCount = 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := base
			tc.mutate(&status)
			if got := networkStatusForNode(canonicalV31NetworkID, status, canonicalV31GenesisHash); got != "mainnet_verification_required" {
				t.Fatalf("unready node must not activate Mainnet, got %q", got)
			}
		})
	}
}

func TestNativeReserveSignerRequiresPinnedV31Mainnet(t *testing.T) {
	ready := p2p.Status{
		GenesisHash: canonicalV31GenesisHash,
		TipHash: "canonical-tip",
		ActivePeerCount: 1,
		SynchronizedPeerCount: 1,
	}
	if !nativeReserveSignerEnabled(ready, canonicalV31GenesisHash) {
		t.Fatal("signer should accept the pinned V31 identity after peer synchronization")
	}
	ready.GenesisHash = "wrong-genesis"
	if nativeReserveSignerEnabled(ready, canonicalV31GenesisHash) {
		t.Fatal("signer must reject a node with a different Genesis")
	}
	ready.GenesisHash = canonicalV31GenesisHash
	ready.SynchronizedPeerCount = 0
	if nativeReserveSignerEnabled(ready, canonicalV31GenesisHash) {
		t.Fatal("signer must reject a node without a synchronized peer")
	}
}

func TestBitcoinMainnetBroadcastDisabledByDefault(t *testing.T) {
	t.Setenv("BITCOIN_MAINNET_BROADCAST_ENABLED", "")
	if bitcoinMainnetBroadcastEnabled() {
		t.Fatal("Bitcoin Mainnet broadcast must remain disabled by default")
	}
}

func TestBitcoinMainnetBroadcastRequiresExplicitTrue(t *testing.T) {
	for _, value := range []string{"false", "1", "yes", "TRUE "} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("BITCOIN_MAINNET_BROADCAST_ENABLED", value)
			want := value == "TRUE " || value == "true "
			if got := bitcoinMainnetBroadcastEnabled(); got != want {
				t.Fatalf("broadcast gate for %q = %t, want %t", value, want, got)
			}
		})
	}
}

func TestWalletSpendableUTXOsExcludeImmatureAndLockedOutputs(t *testing.T) {
	utxos := []core.UTXO{
		{Outpoint: core.Outpoint{TxID: "immature", Index: 0}, Output: core.TxOutput{Value: 10, Address: "btc-owner"}, Coinbase: true, Height: 50},
		{Outpoint: core.Outpoint{TxID: "mature", Index: 0}, Output: core.TxOutput{Value: 20, Address: "btc-owner"}, Coinbase: true, Height: 1},
		{Outpoint: core.Outpoint{TxID: "ordinary", Index: 0}, Output: core.TxOutput{Value: 30, Address: "btc-owner"}},
		{Outpoint: core.Outpoint{TxID: "pool", Index: 0}, Output: core.TxOutput{Value: 40, Address: "btc-owner", PoolID: "pool-1"}},
		{Outpoint: core.Outpoint{TxID: "amm", Index: 0}, Output: core.TxOutput{Value: 50, Address: "btc-owner", AMMReservePoolID: "amm-1"}},
		{Outpoint: core.Outpoint{TxID: "lp", Index: 0}, Output: core.TxOutput{Value: 60, Address: "btc-owner", LPTokenPoolID: "amm-1"}},
		{Outpoint: core.Outpoint{TxID: "reserved", Index: 0}, Output: core.TxOutput{Value: 70, Address: "btc-owner"}},
	}
	reserved := map[string]bool{core.Key(utxos[6].Outpoint): true}
	got, total := walletSpendableUTXOs(utxos, reserved, 101)
	if len(got) != 2 || total != 50 {
		t.Fatalf("got %d spendable UTXOs totaling %d; want 2 totaling 50", len(got), total)
	}
	if got[0].Outpoint.TxID != "mature" || got[1].Outpoint.TxID != "ordinary" {
		t.Fatalf("unexpected spendable UTXOs: %+v", got)
	}
}

func TestWalletSpendableUTXOsRejectFutureCoinbaseHeight(t *testing.T) {
	u := core.UTXO{Outpoint: core.Outpoint{TxID: "future", Index: 0}, Output: core.TxOutput{Value: 1, Address: "btc-owner"}, Coinbase: true, Height: 200}
	got, total := walletSpendableUTXOs([]core.UTXO{u}, nil, 100)
	if len(got) != 0 || total != 0 {
		t.Fatalf("future coinbase output incorrectly spendable: %+v total=%d", got, total)
	}
}
