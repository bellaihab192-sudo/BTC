package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type stateStore struct {
	mu   sync.Mutex
	path string
}

type storedState struct {
	Version int           `json:"version"`
	Events  []observation `json:"events"`
}

func newStateStore(path string) (*stateStore, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("EVM_STATE_FILE is required; mount a persistent volume")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create state directory: %w", err)
	}
	s := &stateStore{path: path}
	if _, err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *stateStore) load() (storedState, error) {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return storedState{Version: 1, Events: []observation{}}, nil
	}
	if err != nil {
		return storedState{}, fmt.Errorf("read EVM state: %w", err)
	}
	var state storedState
	if err := json.Unmarshal(raw, &state); err != nil {
		return storedState{}, fmt.Errorf("decode EVM state: %w", err)
	}
	if state.Version != 1 || state.Events == nil {
		return storedState{}, errors.New("unsupported or invalid EVM state file")
	}
	return state, nil
}

func eventKey(e observation) string {
	return strings.ToLower(e.ChainID) + ":" + strings.ToLower(e.GenesisHash) + ":" + strings.ToLower(e.TxHash) + ":" + strings.ToLower(e.LogIndex)
}

// ReplaceRange makes repeated scans idempotent and removes observations that
// disappeared from the canonical chain during a reorg in the rescanned range.
// A single process must own this file; do not run multiple replicas on one file.
func (s *stateStore) ReplaceRange(fromBlock, toBlock string, fresh []observation) error {
	from, err := strconv.ParseUint(fromBlock, 0, 64)
	if err != nil {
		return errors.New("invalid from block for persistence")
	}
	to, err := strconv.ParseUint(toBlock, 0, 64)
	if err != nil || to < from {
		return errors.New("invalid to block for persistence")
	}
	for _, e := range fresh {
		n, err := strconv.ParseUint(e.BlockNumber, 0, 64)
		if err != nil || n < from || n > to {
			return errors.New("observation outside persisted scan range")
		}
		if e.CreditCreated {
			return errors.New("observer cannot persist credit-created events")
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.load()
	if err != nil {
		return err
	}
	kept := make([]observation, 0, len(state.Events)+len(fresh))
	for _, old := range state.Events {
		n, err := strconv.ParseUint(old.BlockNumber, 0, 64)
		if err != nil {
			return errors.New("corrupt stored block number")
		}
		if n < from || n > to {
			kept = append(kept, old)
		}
	}
	seen := make(map[string]bool, len(kept)+len(fresh))
	for _, e := range kept {
		seen[eventKey(e)] = true
	}
	for _, e := range fresh {
		key := eventKey(e)
		if !seen[key] {
			kept = append(kept, e)
			seen[key] = true
		}
	}
	sort.Slice(kept, func(i, j int) bool {
		a, _ := strconv.ParseUint(kept[i].BlockNumber, 0, 64)
		b, _ := strconv.ParseUint(kept[j].BlockNumber, 0, 64)
		if a == b {
			return eventKey(kept[i]) < eventKey(kept[j])
		}
		return a < b
	})
	state.Events = kept
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".evm-state-*")
	if err != nil {
		return fmt.Errorf("create state temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err = tmp.Chmod(0600); err == nil {
		_, err = tmp.Write(raw)
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write EVM state: %w", err)
	}
	if err = os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("commit EVM state: %w", err)
	}
	dirHandle, err := os.Open(filepath.Dir(s.path))
	if err == nil {
		err = dirHandle.Sync()
		_ = dirHandle.Close()
	}
	if err != nil {
		return fmt.Errorf("sync EVM state directory: %w", err)
	}
	return nil
}

func (s *stateStore) Events() ([]observation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.load()
	if err != nil {
		return nil, err
	}
	return state.Events, nil
}
