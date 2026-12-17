package wallet

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"testing"

	"bitcoin-core-v3/internal/core"
)

func makeBrowserBackupForTest(t *testing.T, password string) ([]byte, *Wallet) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(browserBackupPayload{
		PrivateKey: base64.StdEncoding.EncodeToString(priv.Seed()),
		PublicKey:  base64.StdEncoding.EncodeToString(pub),
	})
	if err != nil {
		t.Fatal(err)
	}
	salt := make([]byte, 16)
	iv := make([]byte, 12)
	if _, err = rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	if _, err = rand.Read(iv); err != nil {
		t.Fatal(err)
	}
	key := pbkdf2SHA256([]byte(password), salt, browserBackupIterations, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	envelope := browserBackupEnvelope{
		Format: "btc-wallet-backup-v1", KDF: "PBKDF2-SHA256-310000", Cipher: "AES-256-GCM",
		Salt: base64.StdEncoding.EncodeToString(salt), IV: base64.StdEncoding.EncodeToString(iv),
		Ciphertext: base64.StdEncoding.EncodeToString(gcm.Seal(nil, iv, payload, nil)),
	}
	data, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return data, &Wallet{Address: core.Address(pub)}
}

func TestLoadBrowserBackup(t *testing.T) {
	password := "correct horse battery staple"
	data, want := makeBrowserBackupForTest(t, password)
	got, err := LoadBrowserBackup(data, password)
	if err != nil {
		t.Fatal(err)
	}
	if got.Address != want.Address {
		t.Fatalf("address mismatch: got %s want %s", got.Address, want.Address)
	}
	if _, err = LoadBrowserBackup(data, "wrong password"); err == nil {
		t.Fatal("expected wrong password to fail")
	}
}

func TestLoadBrowserBackupRejectsMalformedEnvelope(t *testing.T) {
	if _, err := LoadBrowserBackup([]byte(`{"format":"unknown"}`), "password"); err == nil {
		t.Fatal("expected unsupported format to fail")
	}
	if _, err := LoadBrowserBackup(make([]byte, (1<<20)+1), "password"); err == nil {
		t.Fatal("expected oversized backup to fail")
	}
}
