// Package txpool provides a bounded, deterministic EIP-1559 pending pool.
// It is isolated from native UTXO mempool and is not wired into block consensus.
package txpool

import (
	"bytes"
	"errors"
	"math/big"
	"sort"
	"sync"

	evmtx "bitcoin-core-v3/internal/evm/tx"
)

var (
	ErrConfig           = errors.New("invalid EVM txpool configuration")
	ErrAccountState     = errors.New("EVM account state unavailable")
	ErrAlreadyKnown     = errors.New("EVM transaction already known")
	ErrNonceTooLow      = errors.New("EVM transaction nonce is stale")
	ErrNonceGap         = errors.New("EVM transaction nonce gap exceeds limit")
	ErrUnderpriced      = errors.New("EVM transaction fee cap is below current base fee")
	ErrInsufficientFund = errors.New("EVM sender cannot cover maximum transaction cost")
	ErrPoolFull         = errors.New("EVM transaction pool is full")
	ErrSenderPoolFull   = errors.New("EVM sender queue is full")
	ErrReplacementFee   = errors.New("replacement transaction does not satisfy fee bump")
	ErrGasLimit         = errors.New("EVM transaction gas limit exceeds block limit")
	ErrIntrinsicGas     = errors.New("EVM transaction gas limit is below intrinsic gas")
)

// AccountReader must return a consistent canonical EVM account snapshot.
type AccountReader interface {
	Account(address [20]byte) (nonce uint64, balance *big.Int, err error)
}

type Config struct {
	ChainID             *big.Int
	BaseFee             *big.Int
	BlockGasLimit       uint64
	MaxTransactions     int
	MaxPerSender        int
	MaxNonceGap         uint64
	PriceBumpPercent    uint64
	MinimumPriorityFee  *big.Int
	IntrinsicGas        func(*evmtx.Decoded) (uint64, error)
}

type Pool struct {
	mu      sync.Mutex
	cfg     Config
	state   AccountReader
	bySender map[[20]byte]map[uint64]*evmtx.Decoded
	byHash  map[[32]byte][20]byte
	count   int
}

func New(cfg Config, state AccountReader) (*Pool, error) {
	if cfg.ChainID == nil || cfg.ChainID.Sign() <= 0 || cfg.BaseFee == nil || cfg.BaseFee.Sign() < 0 ||
		cfg.BlockGasLimit == 0 || cfg.MaxTransactions <= 0 || cfg.MaxPerSender <= 0 ||
		cfg.MaxNonceGap == 0 || state == nil || cfg.IntrinsicGas == nil {
		return nil, ErrConfig
	}
	if cfg.PriceBumpPercent == 0 {
		cfg.PriceBumpPercent = 10
	}
	if cfg.MinimumPriorityFee == nil {
		cfg.MinimumPriorityFee = new(big.Int)
	}
	if cfg.MinimumPriorityFee.Sign() < 0 {
		return nil, ErrConfig
	}
	cfg.ChainID = new(big.Int).Set(cfg.ChainID)
	cfg.BaseFee = new(big.Int).Set(cfg.BaseFee)
	cfg.MinimumPriorityFee = new(big.Int).Set(cfg.MinimumPriorityFee)
	return &Pool{
		cfg: cfg, state: state,
		bySender: make(map[[20]byte]map[uint64]*evmtx.Decoded),
		byHash: make(map[[32]byte][20]byte),
	}, nil
}

func (p *Pool) Add(raw []byte) ([32]byte, error) {
	decoded, err := evmtx.DecodeAndRecover(raw, p.cfg.ChainID)
	if err != nil {
		return [32]byte{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return decoded.Hash, p.addDecodedLocked(decoded)
}

// addDecodedLocked applies admission rules while p.mu is held.
func (p *Pool) addDecodedLocked(decoded *evmtx.Decoded) error {
	if decoded.GasLimit > p.cfg.BlockGasLimit {
		return ErrGasLimit
	}
	if decoded.MaxFeePerGas.Cmp(p.cfg.BaseFee) < 0 {
		return ErrUnderpriced
	}
	if decoded.MaxPriorityFeePerGas.Cmp(p.cfg.MinimumPriorityFee) < 0 {
		return ErrUnderpriced
	}
	intrinsic, intrinsicErr := p.cfg.IntrinsicGas(decoded)
	if intrinsicErr != nil || decoded.GasLimit < intrinsic {
		return ErrIntrinsicGas
	}
	if _, exists := p.byHash[decoded.Hash]; exists {
		return ErrAlreadyKnown
	}
	stateNonce, balance, err := p.state.Account(decoded.Sender)
	if err != nil || balance == nil || balance.Sign() < 0 {
		return ErrAccountState
	}
	if decoded.Nonce < stateNonce {
		return ErrNonceTooLow
	}
	if decoded.Nonce-stateNonce > p.cfg.MaxNonceGap {
		return ErrNonceGap
	}

	queue := p.bySender[decoded.Sender]
	if queue == nil {
		queue = make(map[uint64]*evmtx.Decoded)
	}
	old := queue[decoded.Nonce]
	if old == nil {
		if p.count >= p.cfg.MaxTransactions {
			return ErrPoolFull
		}
		if len(queue) >= p.cfg.MaxPerSender {
			return ErrSenderPoolFull
		}
	} else if !replacementAllowed(old, decoded, p.cfg.PriceBumpPercent) {
		return ErrReplacementFee
	}

	reserved := pendingMaximumCost(queue, decoded.Nonce)
	if old != nil {
		reserved.Sub(reserved, maximumCost(old))
	}
	reserved.Add(reserved, maximumCost(decoded))
	if reserved.Cmp(balance) > 0 {
		return ErrInsufficientFund
	}

	if old != nil {
		delete(p.byHash, old.Hash)
	} else {
		p.count++
	}
	if p.bySender[decoded.Sender] == nil {
		p.bySender[decoded.Sender] = queue
	}
	queue[decoded.Nonce] = decoded
	p.byHash[decoded.Hash] = decoded.Sender
	return nil
}

// Rejected describes a transaction removed while rebuilding the pool against
// a new canonical state (for example after a chain reorganization).
type Rejected struct {
	Hash [32]byte
	Err  error
}

// Revalidate atomically rebuilds the pending pool against the supplied
// canonical account reader and next-block context. Callers should pause block
// production/admission around the canonical-state switch. Transactions are
// replayed in deterministic sender/nonce/fee/hash order; invalid, stale,
// unaffordable, or now-underpriced transactions are dropped and reported.
func (p *Pool) Revalidate(state AccountReader, baseFee *big.Int, blockGasLimit uint64) []Rejected {
	if state == nil || baseFee == nil || baseFee.Sign() < 0 || blockGasLimit == 0 {
		return []Rejected{{Err: ErrConfig}}
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	raws := make([][]byte, 0, p.count)
	for _, queue := range p.bySender {
		for _, tx := range queue {
			raws = append(raws, append([]byte(nil), tx.Raw...))
		}
	}

	type replayItem struct {
		tx *evmtx.Decoded
		raw []byte
	}
	items := make([]replayItem, 0, len(raws))
	rejected := make([]Rejected, 0)
	for _, raw := range raws {
		tx, err := evmtx.DecodeAndRecover(raw, p.cfg.ChainID)
		if err != nil {
			rejected = append(rejected, Rejected{Err: err})
			continue
		}
		items = append(items, replayItem{tx: tx, raw: raw})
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

	p.state = state
	p.cfg.BaseFee = new(big.Int).Set(baseFee)
	p.cfg.BlockGasLimit = blockGasLimit
	p.bySender = make(map[[20]byte]map[uint64]*evmtx.Decoded)
	p.byHash = make(map[[32]byte][20]byte)
	p.count = 0

	for _, item := range items {
		if err := p.addDecodedLocked(item.tx); err != nil {
			rejected = append(rejected, Rejected{Hash: item.tx.Hash, Err: err})
		}
	}
	return rejected
}

func replacementAllowed(old, next *evmtx.Decoded, bump uint64) bool {
	return next.MaxFeePerGas.Cmp(requiredBump(old.MaxFeePerGas, bump)) >= 0 &&
		next.MaxPriorityFeePerGas.Cmp(requiredBump(old.MaxPriorityFeePerGas, bump)) >= 0
}

func requiredBump(old *big.Int, percent uint64) *big.Int {
	increase := new(big.Int).Mul(old, new(big.Int).SetUint64(percent))
	increase.Add(increase, big.NewInt(99))
	increase.Div(increase, big.NewInt(100))
	return new(big.Int).Add(new(big.Int).Set(old), increase)
}

func maximumCost(tx *evmtx.Decoded) *big.Int {
	gas := new(big.Int).Mul(new(big.Int).SetUint64(tx.GasLimit), tx.MaxFeePerGas)
	return gas.Add(gas, tx.Value)
}

func pendingMaximumCost(queue map[uint64]*evmtx.Decoded, replacingNonce uint64) *big.Int {
	total := new(big.Int)
	for nonce, tx := range queue {
		if nonce != replacingNonce {
			total.Add(total, maximumCost(tx))
		}
	}
	return total
}

type candidate struct {
	tx       *evmtx.Decoded
	effectiveTip *big.Int
}

// SelectForBlock returns a deterministic executable prefix ordered by effective
// tip, then sender bytes, then nonce and hash. It never mutates the pool.
func (p *Pool) SelectForBlock(gasLimit uint64, maxCount int) [][]byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	if gasLimit == 0 || maxCount <= 0 {
		return nil
	}
	if gasLimit > p.cfg.BlockGasLimit {
		gasLimit = p.cfg.BlockGasLimit
	}
	cursors := make(map[[20]byte]uint64, len(p.bySender))
	for sender, queue := range p.bySender {
		stateNonce, _, err := p.state.Account(sender)
		if err == nil {
			cursors[sender] = stateNonce
			_ = queue
		}
	}
	selected := make([][]byte, 0)
	var usedGas uint64
	for len(selected) < maxCount {
		candidates := make([]candidate, 0, len(p.bySender))
		for sender, nonce := range cursors {
			tx := p.bySender[sender][nonce]
			if tx == nil || tx.MaxFeePerGas.Cmp(p.cfg.BaseFee) < 0 {
				continue
			}
			cap := new(big.Int).Sub(tx.MaxFeePerGas, p.cfg.BaseFee)
			tip := new(big.Int).Set(tx.MaxPriorityFeePerGas)
			if tip.Cmp(cap) > 0 {
				tip = cap
			}
			candidates = append(candidates, candidate{tx: tx, effectiveTip: tip})
		}
		if len(candidates) == 0 {
			break
		}
		sort.Slice(candidates, func(i, j int) bool {
			cmp := candidates[i].effectiveTip.Cmp(candidates[j].effectiveTip)
			if cmp != 0 {
				return cmp > 0
			}
			if cmp = bytes.Compare(candidates[i].tx.Sender[:], candidates[j].tx.Sender[:]); cmp != 0 {
				return cmp < 0
			}
			if candidates[i].tx.Nonce != candidates[j].tx.Nonce {
				return candidates[i].tx.Nonce < candidates[j].tx.Nonce
			}
			return bytes.Compare(candidates[i].tx.Hash[:], candidates[j].tx.Hash[:]) < 0
		})
		chosen := candidates[0].tx
		if chosen.GasLimit > gasLimit-usedGas {
			delete(cursors, chosen.Sender)
			continue
		}
		selected = append(selected, append([]byte(nil), chosen.Raw...))
		usedGas += chosen.GasLimit
		cursors[chosen.Sender] = chosen.Nonce + 1
	}
	return selected
}


 // SetBlockContext updates the base fee and gas ceiling for the next candidate
 // block. Chain ID and intrinsic-gas rules remain immutable for this pool.
func (p *Pool) SetBlockContext(baseFee *big.Int, blockGasLimit uint64) error {
	if baseFee == nil || baseFee.Sign() < 0 || blockGasLimit == 0 {
		return ErrConfig
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cfg.BaseFee = new(big.Int).Set(baseFee)
	p.cfg.BlockGasLimit = blockGasLimit
	return nil
}

func (p *Pool) RemoveIncluded(hashes [][32]byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, hash := range hashes {
		sender, ok := p.byHash[hash]
		if !ok {
			continue
		}
		delete(p.byHash, hash)
		queue := p.bySender[sender]
		for nonce, tx := range queue {
			if tx.Hash == hash {
				delete(queue, nonce)
				p.count--
				break
			}
		}
		if len(queue) == 0 {
			delete(p.bySender, sender)
		}
	}
}

func (p *Pool) Count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.count
}
