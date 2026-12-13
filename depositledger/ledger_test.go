package depositledger

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) (Binding, FinalizedEvent, ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	h := sha256.Sum256(pub)
	address := "btc" + hex.EncodeToString(h[:])
	verifierPub, verifierPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	return Binding{AccountID:"account-1", Address:address, PublicKey:hex.EncodeToString(pub)},
		FinalizedEvent{
			EventID:"event-001", NetworkID:"btc-mainnet-v10", NetworkGenesis:"genesis-001",
			SourceNetworkID:"ethereum:1", SourceNetworkGenesis:"eth-genesis-abc",
			AssetKey:"ethereum:erc20:0xaabbcc", TxID:"0xtx", BlockID:"0xblock",
			To:address, AmountBaseUnits:"1250000", Decimals:6, Finality:20,
			RequiredFinality:12, State:"finalized", VerificationSource:"trusted-observer-v1",
		}, verifierPub, verifierPriv
}

func signedApply(t *testing.T, l *Ledger, b Binding, e FinalizedEvent, priv ed25519.PrivateKey) (Credit, bool, error) {
	t.Helper()
	message, err := AttestationMessage(e)
	if err != nil { t.Fatal(err) }
	sig := ed25519.Sign(priv, message)
	return l.ApplyAttestedDeposit(b, e, hex.EncodeToString(sig))
}

func openLedger(t *testing.T, path string, pub ed25519.PublicKey) *Ledger {
	t.Helper()
	l, err := OpenWithVerifier(path, "btc-mainnet-v10", "genesis-001", hex.EncodeToString(pub))
	if err != nil { t.Fatal(err) }
	return l
}

func TestOnlySignedFinalizedBoundDepositIsCreditedOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	b, e, verifierPub, verifierPriv := fixture(t)
	l := openLedger(t, path, verifierPub)
	first, created, err := signedApply(t, l, b, e, verifierPriv)
	if err != nil || !created { t.Fatalf("credit failed: %v %v", created, err) }
	second, created, err := signedApply(t, l, b, e, verifierPriv)
	if err != nil || created || second.PayloadHash != first.PayloadHash { t.Fatalf("duplicate was not idempotent: %v %v", created, err) }
	balance, err := l.Balance(b.AccountID, e.AssetKey)
	if err != nil || balance != "1250000" { t.Fatalf("balance=%s err=%v", balance, err) }
	reopened := openLedger(t, path, verifierPub)
	balance, err = reopened.Balance(b.AccountID, e.AssetKey)
	if err != nil || balance != "1250000" { t.Fatalf("persisted balance=%s err=%v", balance, err) }
}

func TestUnsignedAndUntrustedAttestationsAreRejected(t *testing.T) {
	b, e, verifierPub, verifierPriv := fixture(t)
	l, err := Open(filepath.Join(t.TempDir(), "ledger.json"), "btc-mainnet-v10", "genesis-001")
	if err != nil { t.Fatal(err) }
	if _, _, err = l.ApplyFinalizedDeposit(b, e); err == nil { t.Fatal("unsigned event was accepted") }
	l = openLedger(t, filepath.Join(t.TempDir(), "ledger.json"), verifierPub)
	_, otherPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil { t.Fatal(err) }
	message, _ := AttestationMessage(e)
	badSig := ed25519.Sign(otherPriv, message)
	if _, _, err = l.ApplyAttestedDeposit(b, e, hex.EncodeToString(badSig)); err == nil { t.Fatal("untrusted verifier signature was accepted") }
	validSig := ed25519.Sign(verifierPriv, message)
	tampered := e
	tampered.AmountBaseUnits = "999"
	if _, _, err = l.ApplyAttestedDeposit(b, tampered, hex.EncodeToString(validSig)); err == nil { t.Fatal("modified event with stale signature was accepted") }
}

func TestRejectsInvalidFinalityBindingAndNetworkMetadata(t *testing.T) {
	b, e, verifierPub, verifierPriv := fixture(t)
	l := openLedger(t, filepath.Join(t.TempDir(), "ledger.json"), verifierPub)
	cases := []struct { name string; mutate func(*Binding, *FinalizedEvent) }{
		{"unfinalized", func(_ *Binding, e *FinalizedEvent) { e.State = "confirming" }},
		{"insufficient finality", func(_ *Binding, e *FinalizedEvent) { e.Finality = 2 }},
		{"wrong recipient", func(_ *Binding, e *FinalizedEvent) { e.To = "btc" + strings.Repeat("0", 64) }},
		{"wrong local genesis", func(_ *Binding, e *FinalizedEvent) { e.NetworkGenesis = "other" }},
		{"wrong local network", func(_ *Binding, e *FinalizedEvent) { e.NetworkID = "other" }},
		{"missing source genesis", func(_ *Binding, e *FinalizedEvent) { e.SourceNetworkGenesis = "" }},
		{"missing source chain", func(_ *Binding, e *FinalizedEvent) { e.SourceNetworkID = "" }},
		{"wrong public key", func(b *Binding, _ *FinalizedEvent) { b.PublicKey = strings.Repeat("00", 32) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bb, ee := b, e
			tc.mutate(&bb, &ee)
			if _, _, err := signedApply(t, l, bb, ee, verifierPriv); err == nil { t.Fatal("unsafe deposit was credited") }
		})
	}
}

func TestRejectsConflictingReplayAndInvalidAmounts(t *testing.T) {
	b, e, verifierPub, verifierPriv := fixture(t)
	l := openLedger(t, filepath.Join(t.TempDir(), "ledger.json"), verifierPub)
	if _, _, err := signedApply(t, l, b, e, verifierPriv); err != nil { t.Fatal(err) }
	changed := e
	changed.AmountBaseUnits = "999"
	if _, _, err := signedApply(t, l, b, changed, verifierPriv); err == nil { t.Fatal("conflicting event replay accepted") }
	invalid := e
	invalid.EventID = "event-002"
	invalid.AmountBaseUnits = "-1"
	if _, _, err := signedApply(t, l, b, invalid, verifierPriv); err == nil { t.Fatal("negative amount accepted") }
}

func TestOpenWithVerifierRejectsMalformedPublicKey(t *testing.T) {
	if _, err := OpenWithVerifier(filepath.Join(t.TempDir(), "ledger.json"), "btc-mainnet-v10", "genesis-001", "abcd"); err == nil {
		t.Fatal("malformed verifier key was accepted")
	}
}
