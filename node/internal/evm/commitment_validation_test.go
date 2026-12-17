package execution

import (
	"errors"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestValidateBlockCommitmentAcceptsExactExecution(t *testing.T) {
	cfg := testChainConfig()
	to := common.HexToAddress("0x9000000000000000000000000000000000000009")
	tx, sender := makeSignedCall(t, cfg, 0, to, nil)
	parent := newFundedState(t, sender, to, []byte{0x00})
	result, err := ExecuteBlock(parent, cfg, TestBlockContext(10, 10, 10_000_000, common.Address{}), []*SignedTransaction{tx})
	if err != nil { t.Fatal(err) }
	expected := BlockCommitment{
		StateRoot: result.StateRoot,
		TransactionsRoot: result.Artifacts.TransactionsRoot,
		ReceiptsRoot: result.Artifacts.ReceiptsRoot,
		LogsBloom: result.Artifacts.LogsBloom,
		GasUsed: result.Artifacts.GasUsed,
	}
	if err := ValidateBlockCommitment(expected, result); err != nil {
		t.Fatalf("exact commitment rejected: %v", err)
	}
}

func TestValidateBlockCommitmentRejectsEveryMismatch(t *testing.T) {
	cfg := testChainConfig()
	to := common.HexToAddress("0xa00000000000000000000000000000000000000a")
	tx, sender := makeSignedCall(t, cfg, 0, to, nil)
	parent := newFundedState(t, sender, to, []byte{0x00})
	result, err := ExecuteBlock(parent, cfg, TestBlockContext(11, 11, 10_000_000, common.Address{}), []*SignedTransaction{tx})
	if err != nil { t.Fatal(err) }
	base := BlockCommitment{
		StateRoot: result.StateRoot,
		TransactionsRoot: result.Artifacts.TransactionsRoot,
		ReceiptsRoot: result.Artifacts.ReceiptsRoot,
		LogsBloom: result.Artifacts.LogsBloom,
		GasUsed: result.Artifacts.GasUsed,
	}
	mutations := []func(*BlockCommitment){
		func(c *BlockCommitment) { c.StateRoot = common.HexToHash("0x01") },
		func(c *BlockCommitment) { c.TransactionsRoot = common.HexToHash("0x02") },
		func(c *BlockCommitment) { c.ReceiptsRoot = common.HexToHash("0x03") },
		func(c *BlockCommitment) { c.LogsBloom[0] ^= 0x01 },
		func(c *BlockCommitment) { c.GasUsed++ },
	}
	for i, mutate := range mutations {
		candidate := base
		mutate(&candidate)
		if err := ValidateBlockCommitment(candidate, result); !errors.Is(err, ErrEVMCommitmentMismatch) {
			t.Fatalf("mutation %d: error = %v, want commitment mismatch", i, err)
		}
	}
	if err := ValidateBlockCommitment(base, ExecutedBlock{}); !errors.Is(err, ErrEVMCommitmentMismatch) {
		t.Fatalf("nil execution state: error = %v", err)
	}
}
