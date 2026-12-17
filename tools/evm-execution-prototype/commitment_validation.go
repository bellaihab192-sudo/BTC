package execution

import (
	"errors"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

var ErrEVMCommitmentMismatch = errors.New("EVM block commitment does not match deterministic execution")

// BlockCommitment is the exact set of execution outputs that a containing
// BTC block must commit to. It deliberately contains no chain activation or
// fork configuration.
type BlockCommitment struct {
	StateRoot        common.Hash
	TransactionsRoot common.Hash
	ReceiptsRoot     common.Hash
	LogsBloom        types.Bloom
	GasUsed          uint64
}

// ValidateBlockCommitment compares every committed execution artifact.
// A mismatch rejects the containing candidate block; callers must not commit
// candidate state or advance canonical BTC metadata on error.
func ValidateBlockCommitment(expected BlockCommitment, actual ExecutedBlock) error {
	if actual.State == nil ||
		expected.StateRoot != actual.StateRoot ||
		expected.TransactionsRoot != actual.Artifacts.TransactionsRoot ||
		expected.ReceiptsRoot != actual.Artifacts.ReceiptsRoot ||
		expected.LogsBloom != actual.Artifacts.LogsBloom ||
		expected.GasUsed != actual.Artifacts.GasUsed {
		return ErrEVMCommitmentMismatch
	}
	return nil
}
