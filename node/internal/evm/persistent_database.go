package execution

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/ethdb/leveldb"
	"github.com/ethereum/go-ethereum/triedb"
)

// OpenPersistentStateDatabase opens the durable Geth trie store used by the
// canonical BTC/EVM coordinator. The caller must keep the returned database
// open for the lifetime of all StateDB instances and close it only after P2P
// and RPC have stopped. This function does not create or select a canonical
// state root; startup must recover that root from the paired BTC/EVM journal.
func OpenPersistentStateDatabase(path string) (*state.CachingDB, func() error, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, nil, errors.New("empty persistent EVM database path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, nil, fmt.Errorf("create EVM database parent: %w", err)
	}
	disk, err := leveldb.New(path, 128, 64, "btc-evm-state", false)
	if err != nil {
		return nil, nil, fmt.Errorf("open persistent Geth LevelDB: %w", err)
	}
	trieDatabase := triedb.NewDatabase(rawdb.NewDatabase(disk), triedb.HashDefaults)
	stateDatabase := state.NewDatabase(trieDatabase, nil)
	closeDatabase := func() error {
		trieErr := trieDatabase.Close()
		diskErr := disk.Close()
		return errors.Join(trieErr, diskErr)
	}
	return stateDatabase, closeDatabase, nil
}
