package store

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"

	"bitcoin-core-v3/internal/core"
)

// writeAtomicFile makes the rename the visibility boundary and syncs both the
// file and its parent directory. A successful return therefore means the new
// name is durably recorded by filesystems that honor fsync semantics.
func writeAtomicFile(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Use a unique same-directory temporary file: a fixed ".tmp" name lets
	// concurrent saves truncate or rename one another's in-progress payload.
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(mode); err != nil {
		_ = f.Close()
		return err
	}
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func Save(path string, c *core.Chain) error {
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	return writeAtomicFile(path, b, 0600)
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
		if writeErr := writeAtomicFile(backupPath, b, 0600); writeErr != nil {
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

// SaveMempool atomically persists pending transactions. Callers must
// revalidate them against the current chain on load.
func SaveMempool(path string, txs []core.Transaction) error {
	b, err := json.MarshalIndent(txs, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomicFile(path, b, 0600)
}

// LoadMempool reads persisted transaction candidates. Consensus validation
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
