package execution

import (
	"encoding/json"
	"fmt"
	"math/big"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
)

func reorgTestContext(t *testing.T, height uint64) vm.BlockContext {
	t.Helper()
	ctx, err := NewBitcoinBlockContext(height, int64(height+100), BitcoinBlockContextParams{
		GasLimit: ProductionGasLimit,
		Coinbase: common.Address{},
		Difficulty: big.NewInt(0),
		BaseFee: big.NewInt(1),
		BlobBaseFee: big.NewInt(1),
		GetHash: func(uint64) common.Hash { return common.Hash{} },
	})
	if err != nil { t.Fatal(err) }
	return ctx
}

func reorgTestCommitment(t *testing.T, parent *state.StateDB, cfg *params.ChainConfig, height uint64) BlockCommitment {
	t.Helper()
	executed, err := ExecuteBlock(parent, cfg, reorgTestContext(t, height), nil)
	if err != nil { t.Fatal(err) }
	return BlockCommitment{
		StateRoot: executed.StateRoot,
		TransactionsRoot: executed.Artifacts.TransactionsRoot,
		ReceiptsRoot: executed.Artifacts.ReceiptsRoot,
		LogsBloom: executed.Artifacts.LogsBloom,
		GasUsed: executed.Artifacts.GasUsed,
	}
}

func setupCanonicalReorgTest(t *testing.T) (*CanonicalCoordinator, *state.StateDB, string, string, string, *big.Int) {
	t.Helper()
	db := openCoordinatorTestDB(t)
	cfg := testChainConfig()
	cfg.ChainID = new(big.Int).SetUint64(5166209612270028405)
	profile := validConsensusProfileFixture()
	fingerprint, err := profile.Fingerprint()
	if err != nil { t.Fatal(err) }

	genesisState, err := state.New(types.EmptyRootHash, db)
	if err != nil { t.Fatal(err) }
	genesisDescriptor, genesisRoot, err := PersistStateSnapshot(genesisState.Copy(), db, 0, false)
	if err != nil { t.Fatal(err) }

	journal, err := NewAtomicJournal(filepath.Join(t.TempDir(), "canonical-journal"))
	if err != nil { t.Fatal(err) }
	genesisTip := strings.Repeat("1", 64)
	currentTip1 := strings.Repeat("2", 64)
	currentTip2 := strings.Repeat("3", 64)
	if err := journal.CommitPair("", genesisTip, []byte("btc-genesis"), genesisDescriptor, genesisRoot.Hex(), fingerprint); err != nil { t.Fatal(err) }

	for height, tip := range []string{currentTip1, currentTip2} {
		n := uint64(height + 1)
		descriptor, root, err := PersistStateSnapshot(genesisState.Copy(), db, n, false)
		if err != nil { t.Fatal(err) }
		if err := journal.CommitPair([]string{genesisTip, currentTip1}[height], tip,
			[]byte(fmt.Sprintf("btc-current-%d", n)), descriptor, root.Hex(), fingerprint); err != nil { t.Fatal(err) }
	}
	coordinator := &CanonicalCoordinator{
		Journal: journal, StateDatabase: db, ChainConfig: cfg,
		ChainID: new(big.Int).Set(cfg.ChainID), ProfileFingerprint: fingerprint,
	}
	return coordinator, genesisState, genesisTip, currentTip2, currentTip1, big.NewInt(10)
}

func makeCanonicalReorgTestBlocks(t *testing.T, parent *state.StateDB, cfg *params.ChainConfig, finalTip string, corruptSecond bool) []CanonicalReorgBlock {
	t.Helper()
	blocks := make([]CanonicalReorgBlock, 2)
	for i := range blocks {
		height := uint64(i + 1)
		commitment := reorgTestCommitment(t, parent, cfg, height)
		if corruptSecond && i == 1 {
			commitment.StateRoot = common.HexToHash("0xdead")
		}
		previous := "btc-genesis"
		if i > 0 {
			previous = fmt.Sprintf("btc-candidate-%d", i)
		}
		next := fmt.Sprintf("btc-candidate-%d", i+1)
		blocks[i] = CanonicalReorgBlock{
			Tip: strings.Repeat(fmt.Sprint(i+4), 64),
			BlockNumber: height,
			BlockContext: reorgTestContext(t, height),
			Commitment: commitment,
			ValidateBTC: func(snapshot []byte) ([]byte, error) {
				if string(snapshot) != previous {
					return nil, fmt.Errorf("unexpected BTC parent snapshot %q; want %q", snapshot, previous)
				}
				return []byte(next), nil
			},
		}
	}
	blocks[len(blocks)-1].Tip = finalTip
	return blocks
}

func TestCanonicalReorgKeepsHEADWhenLaterEVMBlockFails(t *testing.T) {
	coordinator, parent, genesisTip, currentTip, _, currentWork := setupCanonicalReorgTest(t)
	failedTip := strings.Repeat("6", 64)
	err := coordinator.ApplyCanonicalReorg(CanonicalReorgRequest{
		ExpectedCurrentTip: currentTip,
		ForkPoint: genesisTip,
		NewTip: failedTip,
		CurrentWork: currentWork,
		CandidateWork: big.NewInt(11),
		Blocks: makeCanonicalReorgTestBlocks(t, parent, coordinator.ChainConfig, failedTip, true),
	})
	if err == nil {
		t.Fatal("reorganization with a bad second EVM commitment was accepted")
	}
	record, btc, _, readErr := coordinator.Journal.ReadCanonical()
	if readErr != nil { t.Fatal(readErr) }
	if record.NewTip != currentTip || string(btc) != "btc-current-2" {
		t.Fatalf("failed later block changed canonical pair: tip=%s btc=%q", record.NewTip, btc)
	}
}

func TestCanonicalReorgPublishesOnlyFullyReplayedBranch(t *testing.T) {
	coordinator, parent, genesisTip, currentTip, _, currentWork := setupCanonicalReorgTest(t)
	newTip := strings.Repeat("7", 64)
	err := coordinator.ApplyCanonicalReorg(CanonicalReorgRequest{
		ExpectedCurrentTip: currentTip,
		ForkPoint: genesisTip,
		NewTip: newTip,
		CurrentWork: currentWork,
		CandidateWork: big.NewInt(11),
		Blocks: makeCanonicalReorgTestBlocks(t, parent, coordinator.ChainConfig, newTip, false),
	})
	if err != nil { t.Fatalf("apply complete heavier branch: %v", err) }
	record, btc, descriptorBytes, err := coordinator.Journal.ReadCanonical()
	if err != nil { t.Fatal(err) }
	var descriptor StateSnapshotDescriptor
	if err := json.Unmarshal(descriptorBytes, &descriptor); err != nil { t.Fatal(err) }
	if record.NewTip != newTip || record.ForkPoint != genesisTip ||
		string(btc) != "btc-candidate-2" || descriptor.BlockNumber != 2 {
		t.Fatalf("canonical pair does not match fully replayed branch: record=%+v btc=%q descriptor=%+v", record, btc, descriptor)
	}
}
