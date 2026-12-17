package execution

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/core/vm"
)

// CanonicalReorgBlock is one block in a complete candidate branch, ordered from
// the common ancestor's child through the candidate tip. ValidateBTC receives
// the preceding candidate BTC snapshot and must return the next validated
// snapshot without mutating canonical node state.
type CanonicalReorgBlock struct {
	Tip             string
	BlockNumber     uint64
	RawTransactions [][]byte
	BlockContext    vm.BlockContext
	Commitment      BlockCommitment
	ValidateBTC     func(previousSnapshot []byte) ([]byte, error)
}

// CanonicalReorgRequest describes a fully replayable branch. The candidate
// branch must have strictly greater cumulative work and terminate at NewTip.
type CanonicalReorgRequest struct {
	ExpectedCurrentTip string
	ForkPoint          string
	NewTip             string
	CurrentWork        *big.Int
	CandidateWork      *big.Int
	Blocks             []CanonicalReorgBlock
}

// ApplyCanonicalReorg replays every BTC/EVM block from the committed common
// ancestor. It keeps all intermediate states private, persists only the final
// EVM trie, then publishes the paired candidate with one HEAD replacement.
// A failed block, invalid commitment, stale parent, or non-heavier branch
// leaves the currently published HEAD unchanged.
func (c *CanonicalCoordinator) ApplyCanonicalReorg(req CanonicalReorgRequest) error {
	if c == nil || c.Journal == nil || c.StateDatabase == nil ||
		c.ChainConfig == nil || c.ChainConfig.ChainID == nil ||
		c.ChainID == nil || c.ChainID.Sign() <= 0 ||
		c.ChainConfig.ChainID.Cmp(c.ChainID) != 0 ||
		!validSnapshotDigest(c.ProfileFingerprint) ||
		!journalHash(req.ExpectedCurrentTip) || !journalHash(req.ForkPoint) ||
		!journalHash(req.NewTip) || req.ExpectedCurrentTip == req.NewTip ||
		req.CurrentWork == nil || req.CandidateWork == nil ||
		req.CandidateWork.Cmp(req.CurrentWork) <= 0 || len(req.Blocks) == 0 {
		return ErrCoordinatorNotConfigured
	}

	current, _, _, err := c.Journal.ReadCanonical()
	if err != nil { return fmt.Errorf("read current canonical pair: %w", err) }
	if current.NewTip != req.ExpectedCurrentTip ||
		current.ProfileFingerprint != c.ProfileFingerprint {
		return ErrCanonicalParentMismatch
	}
	ancestor, err := c.Journal.IsAncestor(req.ForkPoint, req.ExpectedCurrentTip)
	if err != nil { return fmt.Errorf("verify common fork ancestry: %w", err) }
	if !ancestor { return errors.New("reorganization fork point is not an ancestor of current canonical tip") }

	forkRecord, _, forkDescriptor, err := c.Journal.ReadGeneration(req.ForkPoint)
	if err != nil { return fmt.Errorf("read committed fork-point generation: %w", err) }
	if forkRecord.ProfileFingerprint != c.ProfileFingerprint {
		return errors.New("fork-point EVM consensus profile mismatch")
	}
	candidateState, descriptor, err := OpenStateSnapshot(forkDescriptor, c.StateDatabase)
	if err != nil { return fmt.Errorf("open fork-point EVM state: %w", err) }
	bitcoinSnapshot, err := c.readBitcoinGeneration(req.ForkPoint)
	if err != nil { return fmt.Errorf("open fork-point BTC snapshot: %w", err) }

	for i, block := range req.Blocks {
		if !journalHash(block.Tip) || block.ValidateBTC == nil ||
			block.BlockNumber != descriptor.BlockNumber+1 ||
			block.BlockContext.BlockNumber == nil ||
			block.BlockContext.BlockNumber.Cmp(new(big.Int).SetUint64(block.BlockNumber)) != 0 {
			return fmt.Errorf("invalid reorganization block %d context", i)
		}
		if i == len(req.Blocks)-1 && block.Tip != req.NewTip {
			return errors.New("last replayed reorganization block does not match candidate tip")
		}
		nextBitcoin, err := block.ValidateBTC(bitcoinSnapshot)
		if err != nil { return fmt.Errorf("BTC reorg block %d rejected: %w", i, err) }
		if len(nextBitcoin) == 0 { return fmt.Errorf("BTC reorg block %d returned an empty snapshot", i) }

		executed, err := ExecuteCommittedBlock(
			candidateState,
			c.ChainConfig,
			block.BlockContext,
			block.RawTransactions,
			c.ChainID,
			block.Commitment,
		)
		if err != nil { return fmt.Errorf("EVM reorg block %d rejected: %w", i, err) }
		candidateState = executed.State
		bitcoinSnapshot = nextBitcoin
		descriptor.BlockNumber = block.BlockNumber
	}

	encoded, root, err := PersistStateSnapshot(
		candidateState,
		c.StateDatabase,
		descriptor.BlockNumber,
		c.DeleteEmptyObjects,
	)
	if err != nil { return fmt.Errorf("persist replayed EVM branch: %w", err) }

	if err := c.Journal.PreparePairDurable(
		req.ExpectedCurrentTip,
		req.ForkPoint,
		req.NewTip,
		bitcoinSnapshot,
		encoded,
		root.Hex(),
		c.ProfileFingerprint,
	); err != nil {
		return fmt.Errorf("prepare replayed BTC/EVM reorganization: %w", err)
	}
	if err := c.Journal.PublishHEADDurable(req.ExpectedCurrentTip, req.NewTip); err != nil {
		return fmt.Errorf("publish replayed BTC/EVM reorganization: %w", err)
	}
	return nil
}

// readBitcoinGeneration returns the BTC payload from a verified immutable
// journal generation. ReadGeneration already verifies both paired digests.
func (c *CanonicalCoordinator) readBitcoinGeneration(tip string) ([]byte, error) {
	_, bitcoin, _, err := c.Journal.ReadGeneration(tip)
	return bitcoin, err
}
