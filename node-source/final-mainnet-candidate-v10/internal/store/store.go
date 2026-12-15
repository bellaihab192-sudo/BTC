package store

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"

	"bitcoin-core-v3/internal/core"
)

func Save(path string, c *core.Chain) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	tmp := path + ".tmp"
	if e = os.WriteFile(tmp, b, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, path)
}
func Load(path string, difficulty int) (*core.Chain, error) {
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return core.NewGenesis(difficulty), nil
	}
	if e != nil {
		return nil, e
	}
	var c core.Chain
	if e = json.Unmarshal(b, &c); e != nil {
		return nil, e
	}
	if len(c.Blocks) == 0 || c.UTXOs == nil {
		return nil, os.ErrInvalid
	}
	// Rebuild from canonical genesis, never persisted UTXOs. A height-zero
	// candidate database is backed up before migration; populated chains must
	// match the exact v10 genesis and are rejected otherwise.
	rebuilt := core.NewGenesis(c.Difficulty)
	if c.Blocks[0].Hash != rebuilt.Blocks[0].Hash {
		if len(c.Blocks) > 1 {
			return nil, os.ErrInvalid
		}
		backupPath := path + ".pre-v10.bak"
		if _, statErr := os.Stat(backupPath); statErr == nil {
			return nil, os.ErrExist
		} else if !os.IsNotExist(statErr) {
			return nil, statErr
		}
		if writeErr := os.WriteFile(backupPath, b, 0600); writeErr != nil {
			return nil, writeErr
		}
		log.Printf("backed up height-zero pre-v10 candidate state to %s before canonical Genesis migration", backupPath)
	}
	for _, block := range c.Blocks[1:] {
		if e := rebuilt.AddBlock(block); e != nil {
			return nil, e
		}
	}
	return rebuilt, nil
}

// SaveMempool atomically persists the node's pending transactions. It stores
// transactions only; callers must revalidate them against the current chain on load.
func SaveMempool(path string, txs []core.Transaction) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(txs, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err = os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// LoadMempool reads the persisted transaction candidates. Consensus validation
// and conflict checks are deliberately left to the node before admission.
func LoadMempool(path string) ([]core.Transaction, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var txs []core.Transaction
	if err = json.Unmarshal(b, &txs); err != nil {
		return nil, err
	}
	return txs, nil
}
