package evmaddressbinding

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/crypto"
)

// EIP191Verifier performs Ethereum personal_sign recovery using go-ethereum's
// secp256k1 and Keccak implementations. It rejects non-canonical high-S
// signatures and accepts recovery IDs in either 0/1 or legacy 27/28 form.
type EIP191Verifier struct{}

func (EIP191Verifier) RecoverPersonalSignAddress(message []byte, signatureHex string) (string, error) {
	sigText := strings.TrimPrefix(strings.TrimPrefix(signatureHex, "0x"), "0X")
	sig, err := hex.DecodeString(sigText)
	if err != nil || len(sig) != 65 {
		return "", errors.New("EIP-191 signature must be exactly 65 bytes")
	}
	v := sig[64]
	if v == 27 || v == 28 {
		v -= 27
	}
	if v > 1 {
		return "", errors.New("invalid EVM signature recovery identifier")
	}
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:64])
	if !crypto.ValidateSignatureValues(v, r, s, true) {
		return "", errors.New("invalid or non-canonical EVM signature values")
	}
	sig[64] = v
	prefix := []byte(fmt.Sprintf("\x19Ethereum Signed Message:\n%d", len(message)))
	digest := crypto.Keccak256(prefix, message)
	pub, err := crypto.SigToPub(digest, sig)
	if err != nil {
		return "", fmt.Errorf("recover EIP-191 signer: %w", err)
	}
	return strings.ToLower(crypto.PubkeyToAddress(*pub).Hex()), nil
}
