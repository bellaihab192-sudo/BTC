package execution

import (
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/holiman/uint256"
)

func TestStateSnapshotDescriptorReopensCommittedTrie(t *testing.T) {
	database := state.NewDatabaseForTesting()
	parent, err := state.New(types.EmptyRootHash, database)
	if err != nil { t.Fatal(err) }
	candidate := parent.Copy()
	account := common.HexToAddress("0x00000000000000000000000000000000000000c3")
	candidate.SetBalance(account, uint256.NewInt(424242), tracing.BalanceChangeUnspecified)

	encoded, root, err := PersistStateSnapshot(candidate, database, 77, false)
	if err != nil { t.Fatal(err) }
	reopened, descriptor, err := OpenStateSnapshot(encoded, database)
	if err != nil { t.Fatal(err) }
	if descriptor.BlockNumber != 77 || descriptor.Root != root { t.Fatal("descriptor metadata mismatch") }
	if got := reopened.GetBalance(account); got.Cmp(uint256.NewInt(424242)) != 0 { t.Fatalf("reopened balance = %s", got) }
	if got := reopened.IntermediateRoot(false); got != root { t.Fatalf("reopened root %s != %s", got, root) }
	if got := parent.GetBalance(account); !got.IsZero() { t.Fatal("persisting candidate mutated parent") }
}

func TestOpenStateSnapshotRejectsInvalidDescriptor(t *testing.T) {
	database := state.NewDatabaseForTesting()
	for _, payload := range [][]byte{nil, []byte("{}"), []byte("{\"version\":2,\"block_number\":1,\"root\":\"0x0000000000000000000000000000000000000000000000000000000000000000\"}")} {
		if _, _, err := OpenStateSnapshot(payload, database); err == nil { t.Fatal("invalid descriptor accepted") }
	}
}
