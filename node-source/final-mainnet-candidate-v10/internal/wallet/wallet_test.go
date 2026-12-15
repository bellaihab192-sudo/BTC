package wallet

import (
	"path/filepath"
	"testing"
)

func TestWalletSaveLoadAndAddress(t *testing.T) {
	w, e := New()
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "wallet.json")
	if e = w.Save(p); e != nil {
		t.Fatal(e)
	}
	got, e := Load(p)
	if e != nil {
		t.Fatal(e)
	}
	if got.Address != w.Address {
		t.Fatal("address mismatch")
	}
}
