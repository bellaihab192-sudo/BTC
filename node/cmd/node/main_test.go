package main

import (
	"testing"

	"bitcoin-core-v3/internal/core"
	"bitcoin-core-v3/internal/p2p"
)

func TestNetworkStatusRequiresV31IdentityAndCanonicalGenesis(t *testing.T) {
	genesis := core.NewGenesis(12).Blocks[0].Hash
	ready := p2p.Status{
		GenesisHash: genesis,
		TipHash: "canonical-tip",
		ActivePeerCount: 1,
		SynchronizedPeerCount: 1,
	}

	if got := networkStatusForNode("btc-mainnet-v10", ready, genesis); got != "mainnet_verification_required" {
		t.Fatalf("V10 candidate must never activate Mainnet, got %q", got)
	}
	if got := networkStatusForNode("btc-mainnet-v31", ready, genesis); got != "mainnet_verification_required" {
		t.Fatalf("V31 must remain gated until its genesis hash is pinned after ceremony, got %q", got)
	}
	if got := networkStatusForNode("btc-mainnet-v31", ready, "wrong-genesis"); got != "mainnet_verification_required" {
		t.Fatalf("mismatched genesis must block readiness, got %q", got)
	}
}

func TestNetworkStatusRejectsMissingTipOrSynchronizedPeer(t *testing.T) {
	genesis := core.NewGenesis(12).Blocks[0].Hash
	base := p2p.Status{
		GenesisHash: genesis,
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
			if got := networkStatusForNode("btc-mainnet-v31", status, genesis); got != "mainnet_verification_required" {
				t.Fatalf("unready node must not activate Mainnet, got %q", got)
			}
		})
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
