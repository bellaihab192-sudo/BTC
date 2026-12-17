package execution

import (
	"errors"
	"math/big"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethdb/leveldb"
	"github.com/ethereum/go-ethereum/triedb"
	"github.com/holiman/uint256"
)

func openCoordinatorTestDB(t *testing.T) state.Database {
	t.Helper()
	disk, err := leveldb.New(filepath.Join(t.TempDir(), "evm-state"), 16, 16, "evm-coordinator-test", false)
	if err != nil { t.Fatal(err) }
	raw := rawdb.NewDatabase(disk)
	trieDB := triedb.NewDatabase(raw, nil)
	t.Cleanup(func() {
		if err := trieDB.Close(); err != nil { t.Errorf("close trie db: %v", err) }
		if err := raw.Close(); err != nil { t.Errorf("close raw db: %v", err) }
	})
	return state.NewDatabase(trieDB, nil)
}

func TestCanonicalCoordinatorExecutesAndPublishesOnePairedGeneration(t *testing.T) {
	db := openCoordinatorTestDB(t)
	cfg := testChainConfig()
	cfg.ChainID = new(big.Int).SetUint64(5166209612270028405)

	contract := common.HexToAddress("0x1000000000000000000000000000000000000001")
	tx, sender := makeSignedCall(t, cfg, 0, contract, nil)
	rawTx, err := tx.Tx.MarshalBinary()
	if err != nil { t.Fatal(err) }

	parentState, err := state.New(types.EmptyRootHash, db)
	if err != nil { t.Fatal(err) }
	parentState.SetBalance(sender, uint256.NewInt(100_000_000_000_000_000), tracing.BalanceChangeUnspecified)
	parentDescriptor, parentRoot, err := PersistStateSnapshot(parentState.Copy(), db, 0, false)
	if err != nil { t.Fatalf("persist genesis EVM state: %v", err) }
	if _, _, err := OpenStateSnapshot(parentDescriptor, db); err != nil { t.Fatalf("open persisted genesis EVM state: %v", err) }
	profile := validConsensusProfileFixture()
	fingerprint, err := profile.Fingerprint()
	if err != nil { t.Fatal(err) }

	journal, err := NewAtomicJournal(filepath.Join(t.TempDir(), "canonical-journal"))
	if err != nil { t.Fatal(err) }
	parentTip := "1111111111111111111111111111111111111111111111111111111111111111"
	newTip := "2222222222222222222222222222222222222222222222222222222222222222"
	if err := journal.CommitPair("", parentTip, []byte("btc-genesis"), parentDescriptor, parentRoot.Hex(), fingerprint); err != nil {
		t.Fatalf("publish paired genesis: %v", err)
	}

	ctx := TestBlockContext(1, 1, 10_000_000, common.Address{})
	decoded, err := DecodeBlockTransactions([][]byte{rawTx}, cfg.ChainID)
	if err != nil { t.Fatal(err) }
	expected, err := ExecuteBlock(parentState, cfg, ctx, decoded)
	if err != nil { t.Fatalf("precompute expected candidate: %v", err) }
	commitment := BlockCommitment{
		StateRoot: expected.StateRoot,
		TransactionsRoot: expected.Artifacts.TransactionsRoot,
		ReceiptsRoot: expected.Artifacts.ReceiptsRoot,
		LogsBloom: expected.Artifacts.LogsBloom,
		GasUsed: expected.Artifacts.GasUsed,
	}

	coordinator := &CanonicalCoordinator{
		Journal: journal,
		StateDatabase: db,
		ChainConfig: cfg,
		ChainID: new(big.Int).Set(cfg.ChainID),
		ProfileFingerprint: fingerprint,
	}
	validatedBTC := false
	err = coordinator.ApplyCanonicalBlock(CanonicalBlockRequest{
		ExpectedParentTip: parentTip,
		NewTip: newTip,
		BlockNumber: 1,
		RawTransactions: [][]byte{rawTx},
		BlockContext: ctx,
		Commitment: commitment,
		ValidateBTC: func() ([]byte, error) {
			validatedBTC = true
			return []byte("btc-candidate-block-1"), nil
		},
	})
	if err != nil { t.Fatalf("apply paired canonical block: %v", err) }
	if !validatedBTC { t.Fatal("native BTC candidate validator was not called") }

	record, btc, reopened, descriptor, err := coordinator.RecoverCanonical()
	if err != nil { t.Fatalf("recover paired canonical state: %v", err) }
	if record.NewTip != newTip || string(btc) != "btc-candidate-block-1" {
		t.Fatal("recovery did not select the new paired BTC/EVM generation")
	}
	if descriptor.Root != expected.StateRoot || reopened.GetNonce(sender) != 1 {
		t.Fatal("recovered EVM trie does not match executed canonical block")
	}
}

func TestCanonicalCoordinatorLeavesHEADUnchangedWhenBTCValidationFails(t *testing.T) {
	db := openCoordinatorTestDB(t)
	cfg := testChainConfig()
	cfg.ChainID = new(big.Int).SetUint64(5166209612270028405)
	profile := validConsensusProfileFixture()
	fingerprint, err := profile.Fingerprint()
	if err != nil { t.Fatal(err) }

	parentState, err := state.New(types.EmptyRootHash, db)
	if err != nil { t.Fatal(err) }
	descriptor, root, err := PersistStateSnapshot(parentState, db, 0, false)
	if err != nil { t.Fatal(err) }
	journal, err := NewAtomicJournal(filepath.Join(t.TempDir(), "canonical-journal"))
	if err != nil { t.Fatal(err) }
	parentTip := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	newTip := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := journal.CommitPair("", parentTip, []byte("btc-genesis"), descriptor, root.Hex(), fingerprint); err != nil { t.Fatal(err) }

	coordinator := &CanonicalCoordinator{
		Journal: journal, StateDatabase: db, ChainConfig: cfg,
		ChainID: new(big.Int).Set(cfg.ChainID), ProfileFingerprint: fingerprint,
	}
	wantErr := errors.New("native BTC candidate rejected")
	err = coordinator.ApplyCanonicalBlock(CanonicalBlockRequest{
		ExpectedParentTip: parentTip, NewTip: newTip, BlockNumber: 1,
		BlockContext: TestBlockContext(1, 1, 10_000_000, common.Address{}),
		ValidateBTC: func() ([]byte, error) { return nil, wantErr },
	})
	if !errors.Is(err, wantErr) { t.Fatalf("error = %v, want native BTC rejection", err) }
	record, btc, _, err := journal.ReadCanonical()
	if err != nil { t.Fatal(err) }
	if record.NewTip != parentTip || string(btc) != "btc-genesis" {
		t.Fatal("BTC rejection changed canonical paired HEAD")
	}
}
