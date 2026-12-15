package txpool

import (
	"bytes"
	"math/big"
	"testing"

	secp256k1 "github.com/decred/dcrd/dcrec/secp256k1/v4"
	secpECDSA "github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
	"golang.org/x/crypto/sha3"

	evmtx "bitcoin-core-v3/internal/evm/tx"
)

type account struct {
	nonce   uint64
	balance *big.Int
}

type fakeState map[[20]byte]account

func (s fakeState) Account(address [20]byte) (uint64, *big.Int, error) {
	a, ok := s[address]
	if !ok {
		return 0, new(big.Int), nil
	}
	return a.nonce, new(big.Int).Set(a.balance), nil
}

func TestAddAndSelectPreservesSenderNonceOrder(t *testing.T) {
	key := testKey(1)
	raw0, sender := signedTx(t, key, 1337, 0, 100, 20, 21000, 1)
	raw1, _ := signedTx(t, key, 1337, 1, 100, 20, 21000, 1)
	pool := testPool(t, fakeState{sender: {nonce: 0, balance: big.NewInt(10_000_000)}})
	hash0, err := pool.Add(raw0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Add(raw1); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Add(raw0); err != ErrAlreadyKnown {
		t.Fatalf("duplicate error = %v, want ErrAlreadyKnown", err)
	}
	selected := pool.SelectForBlock(50000, 10)
	if len(selected) != 2 {
		t.Fatalf("selected %d transactions, want 2", len(selected))
	}
	first, err := evmtx.DecodeAndRecover(selected[0], big.NewInt(1337))
	if err != nil {
		t.Fatal(err)
	}
	second, err := evmtx.DecodeAndRecover(selected[1], big.NewInt(1337))
	if err != nil {
		t.Fatal(err)
	}
	if first.Nonce != 0 || second.Nonce != 1 {
		t.Fatalf("selected nonces = %d, %d; want 0, 1", first.Nonce, second.Nonce)
	}
	pool.RemoveIncluded([][32]byte{hash0})
	if pool.Count() != 1 {
		t.Fatalf("pool count after inclusion = %d, want 1", pool.Count())
	}
}

func TestRevalidateDropsStaleAndUnaffordableTransactionsAfterReorg(t *testing.T) {
	key := testKey(9)
	raw0, sender := signedTx(t, key, 1337, 0, 100, 20, 21000, 1)
	raw1, _ := signedTx(t, key, 1337, 1, 100, 20, 21000, 1)
	state := fakeState{sender: {nonce: 0, balance: big.NewInt(10_000_000)}}
	pool := testPool(t, state)
	hash0, err := pool.Add(raw0)
	if err != nil {
		t.Fatal(err)
	}
	hash1, err := pool.Add(raw1)
	if err != nil {
		t.Fatal(err)
	}

	// The new canonical branch has already consumed nonce 0.
	state[sender] = account{nonce: 1, balance: big.NewInt(10_000_000)}
	rejected := pool.Revalidate(state, big.NewInt(10), 100000)
	if len(rejected) != 1 || rejected[0].Hash != hash0 || rejected[0].Err != ErrNonceTooLow {
		t.Fatalf("reorg stale rejection = %#v, want nonce-0 stale transaction", rejected)
	}
	if pool.Count() != 1 {
		t.Fatalf("pool count after nonce revalidation = %d, want 1", pool.Count())
	}

	// A canonical balance reduction makes the remaining pending transaction unaffordable.
	state[sender] = account{nonce: 1, balance: new(big.Int)}
	rejected = pool.Revalidate(state, big.NewInt(10), 100000)
	if len(rejected) != 1 || rejected[0].Hash != hash1 || rejected[0].Err != ErrInsufficientFund {
		t.Fatalf("balance revalidation rejection = %#v, want unaffordable nonce-1 transaction", rejected)
	}
	if pool.Count() != 0 {
		t.Fatalf("pool count after balance revalidation = %d, want 0", pool.Count())
	}
}

func TestSelectionUsesEffectiveTipDeterministically(t *testing.T) {
	keyA, keyB := testKey(2), testKey(3)
	rawA, senderA := signedTx(t, keyA, 1337, 0, 100, 20, 21000, 1)
	rawB, senderB := signedTx(t, keyB, 1337, 0, 100, 30, 21000, 1)
	state := fakeState{
		senderA: {nonce: 0, balance: big.NewInt(10_000_000)},
		senderB: {nonce: 0, balance: big.NewInt(10_000_000)},
	}
	pool := testPool(t, state)
	if _, err := pool.Add(rawA); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Add(rawB); err != nil {
		t.Fatal(err)
	}
	selected := pool.SelectForBlock(50000, 2)
	first, err := evmtx.DecodeAndRecover(selected[0], big.NewInt(1337))
	if err != nil {
		t.Fatal(err)
	}
	if first.Sender != senderB {
		t.Fatalf("first sender = %x, want higher-tip sender %x", first.Sender, senderB)
	}
}

func TestReplacementRequiresConfiguredFeeBump(t *testing.T) {
	key := testKey(4)
	oldRaw, sender := signedTx(t, key, 1337, 0, 100, 20, 21000, 1)
	underBumped, _ := signedTx(t, key, 1337, 0, 109, 22, 21000, 1)
	replacement, _ := signedTx(t, key, 1337, 0, 110, 22, 21000, 1)
	pool := testPool(t, fakeState{sender: {nonce: 0, balance: big.NewInt(10_000_000)}})
	if _, err := pool.Add(oldRaw); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Add(underBumped); err != ErrReplacementFee {
		t.Fatalf("under-bumped replacement error = %v, want ErrReplacementFee", err)
	}
	if _, err := pool.Add(replacement); err != nil {
		t.Fatalf("valid replacement rejected: %v", err)
	}
	if pool.Count() != 1 {
		t.Fatalf("pool count after replacement = %d, want 1", pool.Count())
	}
}

func TestAdmissionRejectsStaleGapUnderpricedAndInsufficientBalance(t *testing.T) {
	key := testKey(5)
	raw0, sender := signedTx(t, key, 1337, 0, 100, 20, 21000, 1)
	rawFar, _ := signedTx(t, key, 1337, 11, 100, 20, 21000, 1)

	stalePool := testPool(t, fakeState{sender: {nonce: 1, balance: big.NewInt(10_000_000)}})
	if _, err := stalePool.Add(raw0); err != ErrNonceTooLow {
		t.Fatalf("stale nonce error = %v, want ErrNonceTooLow", err)
	}
	gapPool := testPool(t, fakeState{sender: {nonce: 0, balance: big.NewInt(10_000_000)}})
	if _, err := gapPool.Add(rawFar); err != ErrNonceGap {
		t.Fatalf("nonce gap error = %v, want ErrNonceGap", err)
	}
	poorPool := testPool(t, fakeState{sender: {nonce: 0, balance: big.NewInt(1000)}})
	if _, err := poorPool.Add(raw0); err != ErrInsufficientFund {
		t.Fatalf("insufficient balance error = %v, want ErrInsufficientFund", err)
	}
	underpricedPool := testPoolWithBaseFee(t, fakeState{sender: {nonce: 0, balance: big.NewInt(10_000_000)}}, 101)
	if _, err := underpricedPool.Add(raw0); err != ErrUnderpriced {
		t.Fatalf("underpriced error = %v, want ErrUnderpriced", err)
	}
}

func TestAdmissionEnforcesBlockAndIntrinsicGasLimits(t *testing.T) {
	key := testKey(6)
	raw, sender := signedTx(t, key, 1337, 0, 100, 20, 21000, 1)
	state := fakeState{sender: {nonce: 0, balance: big.NewInt(10_000_000)}}
	pool := testPoolWithGas(t, state, 20000, 21000)
	if _, err := pool.Add(raw); err != ErrGasLimit {
		t.Fatalf("block gas limit error = %v, want ErrGasLimit", err)
	}
	pool = testPoolWithGas(t, state, 50000, 25000)
	if _, err := pool.Add(raw); err != ErrIntrinsicGas {
		t.Fatalf("intrinsic gas error = %v, want ErrIntrinsicGas", err)
	}
}

func TestPoolCapacityAndBlockContext(t *testing.T) {
	keyA, keyB := testKey(7), testKey(8)
	rawA, senderA := signedTx(t, keyA, 1337, 0, 100, 20, 21000, 1)
	rawB, senderB := signedTx(t, keyB, 1337, 0, 100, 20, 21000, 1)
	state := fakeState{
		senderA: {nonce: 0, balance: big.NewInt(10_000_000)},
		senderB: {nonce: 0, balance: big.NewInt(10_000_000)},
	}
	pool := testPool(t, state)
	if _, err := pool.Add(rawA); err != nil {
		t.Fatal(err)
	}
	pool.cfg.MaxTransactions = 1
	if _, err := pool.Add(rawB); err != ErrPoolFull {
		t.Fatalf("capacity error = %v, want ErrPoolFull", err)
	}
	if err := pool.SetBlockContext(big.NewInt(101), 50000); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Add(rawB); err != ErrUnderpriced {
		t.Fatalf("new base-fee error = %v, want ErrUnderpriced", err)
	}
}

func testPool(t *testing.T, state fakeState) *Pool {
	t.Helper()
	return testPoolWithBaseFee(t, state, 10)
}

func testPoolWithBaseFee(t *testing.T, state fakeState, baseFee int64) *Pool {
	t.Helper()
	return testPoolWithGas(t, state, 100000, 21000, baseFee)
}

func testPoolWithGas(t *testing.T, state fakeState, blockGasLimit, intrinsicGas uint64, baseFees ...int64) *Pool {
	t.Helper()
	baseFee := int64(10)
	if len(baseFees) > 0 {
		baseFee = baseFees[0]
	}
	pool, err := New(Config{
		ChainID: big.NewInt(1337), BaseFee: big.NewInt(baseFee),
		BlockGasLimit: blockGasLimit, MaxTransactions: 10, MaxPerSender: 5,
		MaxNonceGap: 10, PriceBumpPercent: 10, MinimumPriorityFee: big.NewInt(1),
		IntrinsicGas: func(tx *evmtx.Decoded) (uint64, error) { return intrinsicGas, nil },
	}, state)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func testKey(last byte) *secp256k1.PrivateKey {
	key := make([]byte, 32)
	key[31] = last
	return secp256k1.PrivKeyFromBytes(key)
}

func signedTx(t *testing.T, key *secp256k1.PrivateKey, chainID int64, nonce uint64, maxFee, tip int64, gasLimit uint64, value int64) ([]byte, [20]byte) {
	t.Helper()
	to := bytes.Repeat([]byte{0x44}, 20)
	fields := [][]byte{
		rlpBytes(big.NewInt(chainID).Bytes()),
		rlpBytes(new(big.Int).SetUint64(nonce).Bytes()),
		rlpBytes(big.NewInt(tip).Bytes()),
		rlpBytes(big.NewInt(maxFee).Bytes()),
		rlpBytes(new(big.Int).SetUint64(gasLimit).Bytes()),
		rlpBytes(to),
		rlpBytes(big.NewInt(value).Bytes()),
		rlpBytes(nil),
		rlpList(nil),
	}
	unsigned := append([]byte{evmtx.DynamicFeeTxType}, rlpList(fields)...)
	h := sha3.NewLegacyKeccak256()
	_, _ = h.Write(unsigned)
	signingHash := h.Sum(nil)
	compact := secpECDSA.SignCompact(key, signingHash, false)
	parity := compact[0] - 27
	if parity > 1 {
		t.Fatalf("unsupported recovery id %d", parity)
	}
	fields = append(fields,
		rlpBytes(new(big.Int).SetUint64(uint64(parity)).Bytes()),
		rlpBytes(new(big.Int).SetBytes(compact[1:33]).Bytes()),
		rlpBytes(new(big.Int).SetBytes(compact[33:65]).Bytes()),
	)
	raw := append([]byte{evmtx.DynamicFeeTxType}, rlpList(fields)...)
	pub := key.PubKey().SerializeUncompressed()
	ah := sha3.NewLegacyKeccak256()
	_, _ = ah.Write(pub[1:])
	addressHash := ah.Sum(nil)
	var sender [20]byte
	copy(sender[:], addressHash[12:])
	return raw, sender
}

func rlpBytes(value []byte) []byte {
	if len(value) == 1 && value[0] < 0x80 {
		return append([]byte(nil), value...)
	}
	if len(value) <= 55 {
		return append([]byte{byte(0x80 + len(value))}, value...)
	}
	length := lengthBytes(uint64(len(value)))
	out := []byte{byte(0xb7 + len(length))}
	out = append(out, length...)
	return append(out, value...)
}

func rlpList(items [][]byte) []byte {
	payload := make([]byte, 0)
	for _, item := range items {
		payload = append(payload, item...)
	}
	if len(payload) <= 55 {
		return append([]byte{byte(0xc0 + len(payload))}, payload...)
	}
	length := lengthBytes(uint64(len(payload)))
	out := []byte{byte(0xf7 + len(length))}
	out = append(out, length...)
	return append(out, payload...)
}

func lengthBytes(length uint64) []byte {
	var buf [8]byte
	for i := 7; i >= 0 && length > 0; i-- {
		buf[i] = byte(length)
		length >>= 8
	}
	first := 0
	for first < len(buf) && buf[first] == 0 {
		first++
	}
	return append([]byte(nil), buf[first:]...)
}
