package amm

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
)

const persistenceVersion = 1

type persistedState struct {
	Version int          `json:"version"`
	Pools   []EnginePool `json:"pools"`
	Hash    string       `json:"state_hash"`
}

func canonicalPools(pools []EnginePool) []EnginePool {
	out := make([]EnginePool, len(pools))
	for i := range pools {
		out[i] = clonePool(&pools[i])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func stateHash(version int, pools []EnginePool) (string, error) {
	payload, err := json.Marshal(struct {
		Version int          `json:"version"`
		Pools   []EnginePool `json:"pools"`
	}{version, canonicalPools(pools)})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func validatePersistedPool(p EnginePool) error {
	if p.ID == "" || len(p.ID) > 96 || p.Asset0 == "" || p.Asset1 == "" || p.Asset0 == p.Asset1 {
		return errors.New("invalid pool identity")
	}
	if p.Reserve0 <= 0 || p.Reserve1 <= 0 || p.TotalShares <= 0 || p.FeeBPS < 0 || p.FeeBPS >= FeeDenominator {
		return errors.New("invalid pool reserves, shares, or fee")
	}
	if len(p.LPBalances) == 0 {
		return errors.New("pool has no LP owners")
	}
	var sum int64
	for owner, shares := range p.LPBalances {
		if owner == "" || shares <= 0 || sum > math.MaxInt64-shares {
			return errors.New("invalid LP owner balance or overflow")
		}
		sum += shares
	}
	if sum != p.TotalShares {
		return errors.New("LP balances do not equal total shares")
	}
	return nil
}

// Save atomically writes a deterministic, checksummed development snapshot.
// This file is not consensus state and must never be used as proof of reserves.
func (e *Engine) Save(path string) error {
	if path == "" {
		return errors.New("snapshot path is required")
	}
	e.mu.RLock()
	pools := make([]EnginePool, 0, len(e.pools))
	for _, p := range e.pools {
		pools = append(pools, clonePool(p))
	}
	e.mu.RUnlock()
	pools = canonicalPools(pools)
	for _, p := range pools {
		if err := validatePersistedPool(p); err != nil {
			return fmt.Errorf("pool %s: %w", p.ID, err)
		}
	}
	hash, err := stateHash(persistenceVersion, pools)
	if err != nil {
		return err
	}
	payload, err := json.MarshalIndent(persistedState{Version: persistenceVersion, Pools: pools, Hash: hash}, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".amm-state-*.tmp")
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
	return nil
}

// LoadEngine verifies the snapshot checksum and all pool accounting invariants.
func LoadEngine(path string) (*Engine, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return NewEngine(), nil
		}
		return nil, err
	}
	var state persistedState
	if err = json.Unmarshal(b, &state); err != nil {
		return nil, err
	}
	if state.Version != persistenceVersion {
		return nil, fmt.Errorf("unsupported AMM snapshot version %d", state.Version)
	}
	if len(state.Pools) > 100_000 {
		return nil, errors.New("too many pools in AMM snapshot")
	}
	seen := make(map[string]bool, len(state.Pools))
	for _, p := range state.Pools {
		if seen[p.ID] {
			return nil, errors.New("duplicate pool id in AMM snapshot")
		}
		seen[p.ID] = true
		if err := validatePersistedPool(p); err != nil {
			return nil, fmt.Errorf("pool %s: %w", p.ID, err)
		}
	}
	expected, err := stateHash(state.Version, state.Pools)
	if err != nil {
		return nil, err
	}
	if state.Hash == "" || state.Hash != expected {
		return nil, errors.New("AMM snapshot checksum mismatch")
	}
	engine := NewEngine()
	for i := range state.Pools {
		p := clonePool(&state.Pools[i])
		engine.pools[p.ID] = &p
	}
	return engine, nil
}

// Pools returns a stable, sorted copy suitable for read-only API responses.
func (e *Engine) Pools() []EnginePool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	pools := make([]EnginePool, 0, len(e.pools))
	for _, p := range e.pools {
		pools = append(pools, clonePool(p))
	}
	return canonicalPools(pools)
}
