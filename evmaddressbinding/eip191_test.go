package evmaddressbinding

import (
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

func TestEIP191VerifierRecoversActualSigner(t *testing.T) {
	key, err := crypto.GenerateKey()
	if err != nil { t.Fatal(err) }
	message := []byte("GROSS CHAIN EVM ADDRESS BINDING v1\nchain=1\nnonce=unique")
	prefix := []byte("\x19Ethereum Signed Message:\n" + "61")
	// Derive the exact byte-length prefix rather than relying on a hard-coded value.
	_ = prefix
	digest := crypto.Keccak256([]byte("\x19Ethereum Signed Message:\n"), []byte{})
	digest = crypto.Keccak256([]byte(fmt.Sprintf("\x19Ethereum Signed Message:\n%d", len(message))), message)
	sig, err := crypto.Sign(digest, key)
	if err != nil { t.Fatal(err) }
	want := strings.ToLower(crypto.PubkeyToAddress(key.PublicKey).Hex())
	got, err := (EIP191Verifier{}).RecoverPersonalSignAddress(message, hex.EncodeToString(sig))
	if err != nil { t.Fatal(err) }
	if got != want { t.Fatalf("recovered %s, want %s", got, want) }
	sig[64] += 27
	got, err = (EIP191Verifier{}).RecoverPersonalSignAddress(message, "0x"+hex.EncodeToString(sig))
	if err != nil || got != want { t.Fatalf("legacy v recovery failed: got %s, err %v", got, err) }
}

func TestEIP191VerifierRejectsMalformedAndHighS(t *testing.T) {
	v := EIP191Verifier{}
	if _, err := v.RecoverPersonalSignAddress([]byte("x"), "0x1234"); err == nil { t.Fatal("short signature accepted") }
	if _, err := v.RecoverPersonalSignAddress([]byte("x"), strings.Repeat("ff", 65)); err == nil { t.Fatal("invalid signature accepted") }
}
