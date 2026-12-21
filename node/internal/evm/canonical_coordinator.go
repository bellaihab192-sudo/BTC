package execution

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
)

var (
	ErrCoordinatorNotConfigured = errors.New("canonical BTC/EVM coordinator is not configured")
	ErrCanonicalParentMismatch = errors.New("canonical BTC/EVM parent does not match coordinator request")
)

// CanonicalCoordinator is the production-facing orchestration boundary for
// one BTC block and its EVM transition. It never mutates the caller's BTC chain.
// The native validator must build and validate an isolated BTC candidate and
// return its complete serialized snapshot. Only after both domains validate
// does this coordinator persist the EVM trie, prepare the paired generation,
// and publish the single canonical HEAD.
type CanonicalCoordinator struct {
	Journal             *AtomicJournal
	StateDatabase       state.Database
	ChainConfig         *params.ChainConfig
	ChainID             *big.Int
	ProfileFingerprint  string
	DeleteEmptyObjects  bool
}

// CanonicalBlockRequest describes a single candidate BTC block. ValidateBTC
// must run the node's real native consensus path against an isolated candidate
// (including PoW, UTXO, difficulty, fees, and block linkage) and return the
// complete candidate chain snapshot. It must not mutate canonical memory or
// publish durable canonical metadata.
type CanonicalBlockRequest struct {
	ExpectedParentTip string
	NewTip            string
	BlockNumber       uint64
	RawTransactions   [][]byte
	BlockContext      vm.BlockContext
	Commitment        BlockCommitment
	ValidateBTC       func() ([]byte, error)
}

// ApplyCanonicalBlock performs the deterministic paired state transition.
// On every error before PublishHEADDurable, the old HEAD remains canonical.
// A trie root committed before a failed journal publication is unreachable
// garbage and is never selected by recovery.
func (c *CanonicalCoordinator) ApplyCanonicalBlock(req CanonicalBlockRequest) error {
	if c == nil || c.Journal == nil || c.StateDatabase == nil ||
		c.ChainConfig == nil || c.ChainConfig.ChainID == nil ||
		c.ChainID == nil || c.ChainID.Sign() <= 0 ||
		c.ChainConfig.ChainID.Cmp(c.ChainID) != 0 ||
		!validSnapshotDigest(c.ProfileFingerprint) || req.ValidateBTC == nil ||
		!journalHash(req.ExpectedParentTip) || !journalHash(req.NewTip) ||
		req.ExpectedParentTip == req.NewTip ||
		req.BlockContext.BlockNumber == nil ||
		req.BlockContext.BlockNumber.Cmp(new(big.Int).SetUint64(req.BlockNumber)) != 0 {
		return ErrCoordinatorNotConfigured
	}

	record, _, parentDescriptor, err := c.Journal.ReadCanonical()
	if err != nil {
		return fmt.Errorf("read canonical paired parent: %w", err)
	}
	if record.NewTip != req.ExpectedParentTip ||
		record.ProfileFingerprint != c.ProfileFingerprint {
		return ErrCanonicalParentMismatch
	}

	// Native BTC validation is performed before EVM execution, on an isolated
	// candidate supplied by the caller. No canonical BTC state may be changed.
	bitcoinSnapshot, err := req.ValidateBTC()
	if err != nil {
		return fmt.Errorf("native BTC candidate rejected: %w", err)
	}
	if len(bitcoinSnapshot) == 0 {
		return errors.New("native BTC validator returned an empty candidate snapshot")
	}

	parentState, parent, err := OpenStateSnapshot(parentDescriptor, c.StateDatabase)
	if err != nil {
		return fmt.Errorf("open canonical EVM parent: %w", err)
	}
	if parent.BlockNumber+1 != req.BlockNumber {
		return errors.New("EVM block number is not the canonical parent's successor")
	}

	candidate, err := ExecuteCommittedBlock(
		parentState,
		c.ChainConfig,
		req.BlockContext,
		req.RawTransactions,
		c.ChainID,
		req.Commitment,
	)
	if err != nil {
		return fmt.Errorf("execute and verify EVM candidate: %w", err)
	}

	descriptor, root, err := PersistStateSnapshot(
		candidate.State,
		c.StateDatabase,
		req.BlockNumber,
		c.DeleteEmptyObjects,
	)
	if err != nil {
		return fmt.Errorf("persist EVM candidate trie: %w", err)
	}
	if root != candidate.StateRoot {
		return errors.New("persisted EVM trie root differs from executed block commitment")
	}

	// CommitPair stages and fsyncs both payloads, then atomically switches
	// the single canonical HEAD. Do not split these operations: HEAD is the
	// only publication point for the paired BTC/EVM generation.
	if err := c.Journal.CommitPair(
		req.ExpectedParentTip,
		req.NewTip,
		bitcoinSnapshot,
		descriptor,
		root.Hex(),
		c.ProfileFingerprint,
	); err != nil {
		return fmt.Errorf("atomically publish paired BTC/EVM generation: %w", err)
	}
	return nil
}

// RecoverCanonical reopens only the generation selected by the durable HEAD.
// It rejects a different profile and verifies the actual geth trie root before
// returning either BTC snapshot bytes or EVM state to the node startup path.
func (c *CanonicalCoordinator) RecoverCanonical() (AtomicCommitRecord, []byte, *state.StateDB, StateSnapshotDescriptor, error) {
	if c == nil || c.Journal == nil || c.StateDatabase == nil ||
		!validSnapshotDigest(c.ProfileFingerprint) {
		return AtomicCommitRecord{}, nil, nil, StateSnapshotDescriptor{}, ErrCoordinatorNotConfigured
	}
	record, bitcoin, descriptorBytes, err := c.Journal.Recover()
	if err != nil {
		return AtomicCommitRecord{}, nil, nil, StateSnapshotDescriptor{}, err
	}
	if record.ProfileFingerprint != c.ProfileFingerprint {
		return AtomicCommitRecord{}, nil, nil, StateSnapshotDescriptor{}, errors.New("canonical EVM profile fingerprint mismatch")
	}
	reopened, descriptor, err := OpenStateSnapshot(descriptorBytes, c.StateDatabase)
	if err != nil {
		return AtomicCommitRecord{}, nil, nil, StateSnapshotDescriptor{}, err
	}
	if descriptor.Root.Hex() != record.EVMStateRoot {
		return AtomicCommitRecord{}, nil, nil, StateSnapshotDescriptor{}, ErrAtomicJournalCorrupt
	}
	return record, bitcoin, reopened, descriptor, nil
}
