package txpool

import (
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	evmtx "bitcoin-core-v3/internal/evm/tx"
)

func TestPendingPersistenceRestartAndCanonicalRevalidation(t *testing.T) {
	key := testKey(21)
	raw0, sender := signedTx(t, key, 1337, 0, 100, 20, 21000, 1)
	raw1, _ := signedTx(t, key, 1337, 1, 100, 20, 21000, 1)
	initial := fakeState{sender: {nonce: 0, balance: big.NewInt(10_000_000)}}
	pool := testPool(t, initial)
	if _, err := pool.Add(raw0); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Add(raw1); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "evm", "pending.json")
	if err := pool.SavePending(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("pending store permissions = %o, want 600", info.Mode().Perm())
	}

	restarted := testPool(t, initial)
	canonicalAfterRestart := fakeState{sender: {nonce: 1, balance: big.NewInt(10_000_000)}}
	rejected := restarted.RestorePending(path, canonicalAfterRestart, big.NewInt(10), 100000)
	if len(rejected) != 1 || rejected[0].Err != ErrNonceTooLow {
		t.Fatalf("restart rejected = %#v, want stale nonce-0 transaction", rejected)
	}
	if restarted.Count() != 1 {
		t.Fatalf("restored pool count = %d, want 1", restarted.Count())
	}
	pending := restarted.PendingRaw()
	if len(pending) != 1 {
		t.Fatalf("pending raw count = %d, want 1", len(pending))
	}
	decoded, err := evmtx.DecodeAndRecover(pending[0], big.NewInt(1337))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Nonce != 1 {
		t.Fatalf("restored nonce = %d, want 1", decoded.Nonce)
	}
}

func TestPendingStoreRejectsTruncationAndWrongChainID(t *testing.T) {
	key := testKey(22)
	raw, _ := signedTx(t, key, 1337, 0, 100, 20, 21000, 1)
	path := filepath.Join(t.TempDir(), "pending.json")
	if err := SavePendingFile(path, [][]byte{raw}); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadPendingFile(path, big.NewInt(1)); !errors.Is(err, ErrPendingStoreCorrupt) {
		t.Fatalf("wrong Chain ID error = %v, want ErrPendingStoreCorrupt", err)
	}
	if err := os.WriteFile(path, []byte(`{"version":1,"transactions":[`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPendingFile(path, big.NewInt(1337)); !errors.Is(err, ErrPendingStoreCorrupt) {
		t.Fatalf("truncated store error = %v, want ErrPendingStoreCorrupt", err)
	}
}

func TestPendingStoreRejectsUnknownFieldsAndOversizedInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pending.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"transactions":[],"unexpected":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPendingFile(path, big.NewInt(1337)); !errors.Is(err, ErrPendingStoreCorrupt) {
		t.Fatalf("unknown field error = %v, want ErrPendingStoreCorrupt", err)
	}
	if err := SavePendingFile(path, make([][]byte, maxPendingStoreCount+1)); !errors.Is(err, ErrPendingStoreLimit) {
		t.Fatalf("oversized count error = %v, want ErrPendingStoreLimit", err)
	}
}

func TestRestoreRawIsAtomicAndRevalidatesCanonicalBalance(t *testing.T) {
	key := testKey(23)
	raw0, sender := signedTx(t, key, 1337, 0, 100, 20, 21000, 1)
	raw1, _ := signedTx(t, key, 1337, 1, 100, 20, 21000, 1)
	state := fakeState{sender: {nonce: 0, balance: big.NewInt(10_000_000)}}
	pool := testPool(t, state)
	if _, err := pool.Add(raw0); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Add(raw1); err != nil {
		t.Fatal(err)
	}

	poorCanonical := fakeState{sender: {nonce: 0, balance: big.NewInt(3_000_000)}}
	rejected := pool.RestoreRaw([][]byte{raw0, raw1}, poorCanonical, big.NewInt(10), 100000)
	if len(rejected) != 1 || rejected[0].Err != ErrInsufficientFund {
		t.Fatalf("balance revalidation rejected = %#v, want one underfunded transaction", rejected)
	}
	if pool.Count() != 1 {
		t.Fatalf("pool count after canonical balance change = %d, want 1", pool.Count())
	}
}
