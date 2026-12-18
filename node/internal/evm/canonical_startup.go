package execution

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/params"
)

// CanonicalStartup is the fully recovered paired state required before a
// mainnet node may expose EVM admission, P2P callbacks, or JSON-RPC.
type CanonicalStartup struct {
	Coordinator *CanonicalCoordinator
	Profile ConsensusProfile
	ProfileFingerprint string
	ChainConfig *params.ChainConfig
	BitcoinSnapshot []byte
	EVMState *state.StateDB
	EVMDescriptor StateSnapshotDescriptor
	closeDatabase func() error
}

// Close releases the persistent Geth database. Call only after every service
// using EVMState or Coordinator has stopped.
func (s *CanonicalStartup) Close() error {
	if s == nil || s.closeDatabase == nil {
		return nil
	}
	closeDatabase := s.closeDatabase
	s.closeDatabase = nil
	return closeDatabase()
}

// OpenCanonicalStartup is deliberately fail-closed: it requires an explicit
// validated profile and an already-published paired BTC/EVM HEAD. It never
// invents a genesis generation or falls back to BTC-only store.Load recovery.
func OpenCanonicalStartup(dataDir, profilePath string) (*CanonicalStartup, error) {
	if dataDir == "" || profilePath == "" {
		return nil, errors.New("canonical EVM startup requires data directory and explicit profile path")
	}
	profile, fingerprint, err := LoadConsensusProfile(profilePath)
	if err != nil {
		return nil, fmt.Errorf("load pinned EVM mainnet profile: %w", err)
	}
	chainConfig, err := BuildGethChainConfig(profile)
	if err != nil {
		return nil, fmt.Errorf("build Geth mainnet chain config: %w", err)
	}
	database, closeDatabase, err := OpenPersistentStateDatabase(filepath.Join(dataDir, "geth", "state"))
	if err != nil {
		return nil, err
	}
	journal, err := NewAtomicJournal(filepath.Join(dataDir, "canonical-btc-evm"))
	if err != nil {
		_ = closeDatabase()
		return nil, fmt.Errorf("open paired BTC/EVM journal: %w", err)
	}
	coordinator := &CanonicalCoordinator{
		Journal: journal,
		StateDatabase: database,
		ChainConfig: chainConfig,
		ChainID: chainConfig.ChainID,
		ProfileFingerprint: fingerprint,
	}
	_, bitcoinSnapshot, evmState, descriptor, err := coordinator.RecoverCanonical()
	if err != nil {
		_ = closeDatabase()
		return nil, fmt.Errorf("recover canonical paired BTC/EVM state; refusing startup: %w", err)
	}
	return &CanonicalStartup{
		Coordinator: coordinator,
		Profile: profile,
		ProfileFingerprint: fingerprint,
		ChainConfig: chainConfig,
		BitcoinSnapshot: bitcoinSnapshot,
		EVMState: evmState,
		EVMDescriptor: descriptor,
		closeDatabase: closeDatabase,
	}, nil
}
