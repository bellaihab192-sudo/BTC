package main

import "testing"

func TestBitcoinMainnetBroadcastDisabledByDefault(t *testing.T) {
	t.Setenv("BITCOIN_MAINNET_BROADCAST_ENABLED", "")
	if bitcoinMainnetBroadcastEnabled() {
		t.Fatal("broadcast must remain disabled when the environment gate is absent")
	}
}

func TestBitcoinMainnetBroadcastRequiresExplicitTrue(t *testing.T) {
	for _, value := range []string{"false", "1", "yes", "TRUE "} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("BITCOIN_MAINNET_BROADCAST_ENABLED", value)
			if value == "TRUE " {
				if !bitcoinMainnetBroadcastEnabled() {
					t.Fatal("case-insensitive explicit true should be accepted")
				}
				return
			}
			if bitcoinMainnetBroadcastEnabled() {
				t.Fatalf("broadcast unexpectedly enabled for %q", value)
			}
		})
	}
}
