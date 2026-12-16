package wallet

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"bitcoin-core-v3/internal/core"
)

const browserBackupIterations = 310000

type browserBackupEnvelope struct {
	Format     string `json:"format"`
	KDF        string `json:"kdf"`
	Cipher     string `json:"cipher"`
	Salt       string `json:"salt"`
	IV         string `json:"iv"`
	Ciphertext string `json:"ciphertext"`
}

type browserBackupPayload struct {
	PrivateKey string `json:"privateKey"`
	PublicKey  string `json:"publicKey"`
}

// LoadBrowserBackup decrypts the AES-256-GCM/PBKDF2 backup exported by the
// official browser wallet. The encrypted backup remains on disk; callers
// should keep the returned private key only for the duration of signing.
func LoadBrowserBackup(data []byte, password string) (*Wallet, error) {
	if len(data) == 0 || len(data) > 1<<20 {
		return nil, errors.New("wallet backup size is invalid")
	}
	if password == "" {
		return nil, errors.New("wallet backup password is required")
	}
	var envelope browserBackupEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, errors.New("wallet backup JSON is invalid")
	}
	if envelope.Format != "btc-wallet-backup-v1" || envelope.KDF != "PBKDF2-SHA256-310000" || envelope.Cipher != "AES-256-GCM" {
		return nil, errors.New("unsupported wallet backup format")
	}
	salt, err := base64.StdEncoding.DecodeString(envelope.Salt)
	if err != nil || len(salt) != 16 {
		return nil, errors.New("wallet backup salt is invalid")
	}
	iv, err := base64.StdEncoding.DecodeString(envelope.IV)
	if err != nil || len(iv) != 12 {
		return nil, errors.New("wallet backup IV is invalid")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(envelope.Ciphertext)
	if err != nil || len(ciphertext) < 16 || len(ciphertext) > 1<<20 {
		return nil, errors.New("wallet backup ciphertext is invalid")
	}
	key := pbkdf2SHA256([]byte(password), salt, browserBackupIterations, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, iv, ciphertext, nil)
	if err != nil {
		return nil, errors.New("wallet backup password is incorrect or backup is damaged")
	}
	var payload browserBackupPayload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return nil, errors.New("wallet backup payload is invalid")
	}
	seed, err := base64.StdEncoding.DecodeString(payload.PrivateKey)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("wallet backup private key is invalid")
	}
	pub, err := base64.StdEncoding.DecodeString(payload.PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("wallet backup public key is invalid")
	}
	privateKey := ed25519.NewKeyFromSeed(seed)
	derivedPub := privateKey.Public().(ed25519.PublicKey)
	if !hmac.Equal(pub, derivedPub) {
		return nil, errors.New("wallet backup public/private key mismatch")
	}
	return &Wallet{
		PublicKey:  hex.EncodeToString(pub),
		PrivateKey: hex.EncodeToString(privateKey),
		Address:    core.Address(pub),
	}, nil
}

func pbkdf2SHA256(password, salt []byte, iterations, keyLen int) []byte {
	const hashLen = 32
	blocks := (keyLen + hashLen - 1) / hashLen
	out := make([]byte, 0, blocks*hashLen)
	for block := 1; block <= blocks; block++ {
		mac := hmac.New(sha256.New, password)
		_, _ = mac.Write(salt)
		_, _ = mac.Write([]byte{byte(block >> 24), byte(block >> 16), byte(block >> 8), byte(block)})
		u := mac.Sum(nil)
		t := append([]byte(nil), u...)
		for i := 1; i < iterations; i++ {
			mac = hmac.New(sha256.New, password)
			_, _ = mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

// BrowserBackupAddress validates/decrypts an imported backup and returns its
// public address without persisting or exposing private key material.
func BrowserBackupAddress(data []byte, password string) (string, error) {
	w, err := LoadBrowserBackup(data, password)
	if err != nil {
		return "", fmt.Errorf("validate reserve wallet backup: %w", err)
	}
	return w.Address, nil
}
