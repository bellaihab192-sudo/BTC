package execution

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/trie"
)

func TestAssembleBlockArtifactsBuildsCanonicalRootsAndCumulativeGas(t *testing.T) {
	cfg := testChainConfig()
	to := common.HexToAddress("0x6000000000000000000000000000000000000006")
	first, _ := makeSignedCall(t, cfg, 0, to, []byte{0x01})
	second, _ := makeSignedCall(t, cfg, 1, to, []byte{0x02})
	txs := types.Transactions{first.Tx, second.Tx}
	log := &types.Log{
		Address: to,
		Topics:  []common.Hash{common.HexToHash("0x1234")},
		Data:    []byte{0xaa, 0xbb},
	}
	applied := []AppliedTransaction{
		{TxHash: first.Hash, Success: true, GasUsed: 21_000, EffectiveGasPrice: big.NewInt(3_000_000_000), Logs: []*types.Log{log}},
		{TxHash: second.Hash, Success: false, GasUsed: 30_000, EffectiveGasPrice: big.NewInt(4_000_000_000)},
	}

	got, err := AssembleBlockArtifacts(txs, applied)
	if err != nil {
		t.Fatalf("AssembleBlockArtifacts: %v", err)
	}
	if got.GasUsed != 51_000 || len(got.Receipts) != 2 {
		t.Fatalf("unexpected aggregate: gas=%d receipts=%d", got.GasUsed, len(got.Receipts))
	}
	if got.Receipts[0].Status != types.ReceiptStatusSuccessful ||
		got.Receipts[1].Status != types.ReceiptStatusFailed {
		t.Fatal("receipt status does not match execution results")
	}
	if got.Receipts[0].CumulativeGasUsed != 21_000 ||
		got.Receipts[1].CumulativeGasUsed != 51_000 {
		t.Fatal("cumulative gas is not monotonic")
	}
	if got.TransactionsRoot != types.DeriveSha(txs, trie.NewStackTrie(nil)) ||
		got.ReceiptsRoot != types.DeriveSha(got.Receipts, trie.NewStackTrie(nil)) {
		t.Fatal("derived transaction or receipt root is inconsistent")
	}
	if got.LogsBloom == (types.Bloom{}) {
		t.Fatal("successful receipt log was not reflected in block bloom")
	}
	// Receipt logs must not alias mutable execution-result memory.
	log.Data[0] = 0xff
	if got.Receipts[0].Logs[0].Data[0] != 0xaa {
		t.Fatal("receipt log data aliases execution result")
	}
}

func TestAssembleBlockArtifactsRejectsMisorderedOrIncompleteResults(t *testing.T) {
	cfg := testChainConfig()
	to := common.HexToAddress("0x7000000000000000000000000000000000000007")
	tx, _ := makeSignedCall(t, cfg, 0, to, nil)
	valid := AppliedTransaction{TxHash: tx.Hash, Success: true, GasUsed: 21_000, EffectiveGasPrice: big.NewInt(1)}
	if _, err := AssembleBlockArtifacts(types.Transactions{tx.Tx}, nil); err == nil {
		t.Fatal("expected transaction/result count mismatch")
	}
	valid.TxHash = common.Hash{}
	if _, err := AssembleBlockArtifacts(types.Transactions{tx.Tx}, []AppliedTransaction{valid}); err == nil {
		t.Fatal("expected transaction hash mismatch")
	}
}

func TestAssembleBlockArtifactsRejectsCumulativeGasOverflow(t *testing.T) {
	cfg := testChainConfig()
	to := common.HexToAddress("0x8000000000000000000000000000000000000008")
	first, _ := makeSignedCall(t, cfg, 0, to, nil)
	second, _ := makeSignedCall(t, cfg, 1, to, nil)
	results := []AppliedTransaction{
		{TxHash: first.Hash, GasUsed: ^uint64(0), EffectiveGasPrice: big.NewInt(1)},
		{TxHash: second.Hash, GasUsed: 1, EffectiveGasPrice: big.NewInt(1)},
	}
	if _, err := AssembleBlockArtifacts(types.Transactions{first.Tx, second.Tx}, results); err == nil {
		t.Fatal("expected cumulative gas overflow rejection")
	}
}
