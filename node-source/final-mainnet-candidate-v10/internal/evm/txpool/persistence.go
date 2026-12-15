package txpool

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"sort"

	evmtx "bitcoin-core-v3/internal/evm/tx"
)

const (
	pendingStoreVersion = 1
	maxPendingStoreBytes = 64 << 20
	maxPendingStoreCount = 10000
)

var (
	ErrPendingStoreCorrupt = errors.New("EVM pending transaction store is corrupt or unsupported")
	ErrPendingStoreLimit   = errors.New("EVM pending transaction store exceeds configured limits")
)

type pendingStoreFile struct {
	Version      int      `json:"version"`
	Transactions [][]byte `json:"transactions"`
}

type decodedPending struct {
	tx  *evmtx.Decoded
	raw []byte
}

// PendingRaw returns a stable copy of the pending raw envelopes. It does not
// expose mutable pool-owned byte slices.
func (p *Pool) PendingRaw() [][]byte {
	p.mu.Lock()
	defer p.mu.Unlock()

	items := make([]*evmtx.Decoded, 0, p.count)
	for _, queue := range p.bySender {
		for _, tx := range queue {
			items = append(items, tx)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if cmp := bytes.Compare(items[i].Sender[:], items[j].Sender[:]); cmp != 0 {
			return cmp < 0
		}
		if items[i].Nonce != items[j].Nonce {
			return items[i].Nonce < items[j].Nonce
		}
		return bytes.Compare(items[i].Hash[:], items[j].Hash[:]) < 0
	})

	out := make([][]byte, 0, len(items))
	for _, tx := range items {
		out = append(out, append([]byte(nil), tx.Raw...))
	}
	return out
}

// SavePending writes a versioned snapshot using a private temporary file,
// fsync, atomic rename, and directory fsync. It stores signed envelopes only;
// account state and admission decisions are never persisted as authoritative.
func (p *Pool) SavePending(path string) error {
	return SavePendingFile(path, p.PendingRaw())
}

// RestorePending loads signed envelopes and rebuilds the pool against the
// caller's already-initialized canonical account reader. The pool remains
// unchanged until the candidate pool has been rebuilt; rejected entries are
// returned for logging/metrics. Call only after canonical state and block
// context are ready, and while block production is paused during a reorg.
func (p *Pool) RestorePending(path string, state AccountReader, baseFee *big.Int, blockGasLimit uint64) []Rejected {
	if state == nil || baseFee == nil || baseFee.Sign() < 0 || blockGasLimit == 0 {
		return []Rejected{{Err: ErrConfig}}
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	raws, err := LoadPendingFile(path, p.cfg.ChainID)
	if err != nil {
		return []Rejected{{Err: err}}
	}
	candidate, err := New(p.cfg, state)
	if err != nil {
		return []Rejected{{Err: err}}
	}
	if err = candidate.SetBlockContext(baseFee, blockGasLimit); err != nil {
		return []Rejected{{Err: err}}
	}
	rejected := candidate.restoreRawLocked(raws)

	p.state = candidate.state
	p.cfg = candidate.cfg
	p.bySender = candidate.bySender
	p.byHash = candidate.byHash
	p.count = candidate.count
	return rejected
}

// RestoreRaw atomically replaces the current pool with transactions admitted
// against the supplied canonical state and next-block context.
func (p *Pool) RestoreRaw(raws [][]byte, state AccountReader, baseFee *big.Int, blockGasLimit uint64) []Rejected {
	if state == nil || baseFee == nil || baseFee.Sign() < 0 || blockGasLimit == 0 {
		return []Rejected{{Err: ErrConfig}}
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	candidate, err := New(p.cfg, state)
	if err != nil {
		return []Rejected{{Err: err}}
	}
	if err = candidate.SetBlockContext(baseFee, blockGasLimit); err != nil {
		return []Rejected{{Err: err}}
	}
	rejected := candidate.restoreRawLocked(raws)

	p.state = candidate.state
	p.cfg = candidate.cfg
	p.bySender = candidate.bySender
	p.byHash = candidate.byHash
	p.count = candidate.count
	return rejected
}

func (p *Pool) restoreRawLocked(raws [][]byte) []Rejected {
	items := make([]decodedPending, 0, len(raws))
	rejected := make([]Rejected, 0)
	for _, raw := range raws {
		tx, err := evmtx.DecodeAndRecover(raw, p.cfg.ChainID)
		if err != nil {
			rejected = append(rejected, Rejected{Err: err})
			continue
		}
		items = append(items, decodedPending{tx: tx, raw: append([]byte(nil), raw...)})
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i].tx, items[j].tx
		if cmp := bytes.Compare(a.Sender[:], b.Sender[:]); cmp != 0 {
			return cmp < 0
		}
		if a.Nonce != b.Nonce {
			return a.Nonce < b.Nonce
		}
		if cmp := a.MaxFeePerGas.Cmp(b.MaxFeePerGas); cmp != 0 {
			return cmp > 0
		}
		if cmp := a.MaxPriorityFeePerGas.Cmp(b.MaxPriorityFeePerGas); cmp != 0 {
			return cmp > 0
		}
		return bytes.Compare(a.Hash[:], b.Hash[:]) < 0
	})

	type senderNonce struct {
		sender [20]byte
		nonce  uint64
	}
	seen := make(map[senderNonce]struct{}, len(items))
	for _, item := range items {
		key := senderNonce{sender: item.tx.Sender, nonce: item.tx.Nonce}
		if _, exists := seen[key]; exists {
			rejected = append(rejected, Rejected{Hash: item.tx.Hash, Err: ErrReplacementFee})
			continue
		}
		seen[key] = struct{}{}
		if _, err := p.Add(item.raw); err != nil {
			rejected = append(rejected, Rejected{Hash: item.tx.Hash, Err: err})
		}
	}
	return rejected
}

// SavePendingFile persists a bounded set of raw signed EIP-1559 envelopes.
func SavePendingFile(path string, raws [][]byte) error {
	if path == "" || len(raws) > maxPendingStoreCount {
		return ErrPendingStoreLimit
	}
	for _, raw := range raws {
		if len(raw) == 0 || len(raw) > evmtx.MaxRawBytes {
			return ErrPendingStoreLimit
		}
	}
	payload, err := json.Marshal(pendingStoreFile{Version: pendingStoreVersion, Transactions: raws})
	if err != nil {
		return err
	}
	if len(payload) > maxPendingStoreBytes {
		return ErrPendingStoreLimit
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err = tmp.Chmod(0600); err == nil {
		_, err = tmp.Write(payload)
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(tmpName, path); err != nil {
		return err
	}
	dirHandle, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer dirHandle.Close()
	if err = dirHandle.Sync(); err != nil {
		return fmt.Errorf("sync pending-store directory: %w", err)
	}
	return nil
}

// LoadPendingFile fails closed on truncation, unknown fields, unsupported
// versions, oversized files, or any envelope that does not match chainID.
func LoadPendingFile(path string, chainID *big.Int) ([][]byte, error) {
	if path == "" || chainID == nil || chainID.Sign() <= 0 {
		return nil, ErrConfig
	}
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > maxPendingStoreBytes {
		return nil, ErrPendingStoreLimit
	}
	decoder := json.NewDecoder(io.LimitReader(file, maxPendingStoreBytes+1))
	decoder.DisallowUnknownFields()
	var snapshot pendingStoreFile
	if err = decoder.Decode(&snapshot); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPendingStoreCorrupt, err)
	}
	var trailing any
	if err = decoder.Decode(&trailing); err != io.EOF {
		return nil, ErrPendingStoreCorrupt
	}
	if snapshot.Version != pendingStoreVersion || len(snapshot.Transactions) > maxPendingStoreCount {
		return nil, ErrPendingStoreCorrupt
	}
	for _, raw := range snapshot.Transactions {
		if len(raw) == 0 || len(raw) > evmtx.MaxRawBytes {
			return nil, ErrPendingStoreCorrupt
		}
		if _, err := evmtx.DecodeAndRecover(raw, chainID); err != nil {
			return nil, fmt.Errorf("%w: invalid transaction envelope: %v", ErrPendingStoreCorrupt, err)
		}
	}
	return snapshot.Transactions, nil
}
