package execution

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestNewBitcoinBlockContextMapsHeightTimeAndCopiesConsensusInputs(t *testing.T) {
	difficulty := big.NewInt(12345)
	baseFee := big.NewInt(7)
	blobFee := big.NewInt(9)
	wantHash := common.HexToHash("0x1234")
	ctx, err := NewBitcoinBlockContext(42, 1700000042, BitcoinBlockContextParams{
		GasLimit: 8_000_000,
		Coinbase: common.HexToAddress("0x1000000000000000000000000000000000000001"),
		Difficulty: difficulty,
		BaseFee: baseFee,
		BlobBaseFee: blobFee,
		GetHash: func(height uint64) common.Hash { if height == 41 { return wantHash }; return common.Hash{} },
	})
	if err != nil { t.Fatal(err) }
	if ctx.BlockNumber.Uint64() != 42 || ctx.Time != 1700000042 || ctx.GasLimit != 8_000_000 {
		t.Fatal("BTC height/time/gas limit mapping mismatch")
	}
	if ctx.GetHash(41) != wantHash { t.Fatal("BLOCKHASH callback was not preserved") }
	if ctx.Random != nil { t.Fatal("PoW adapter must not invent PREVRANDAO") }
	difficulty.SetInt64(1); baseFee.SetInt64(2); blobFee.SetInt64(3)
	if ctx.Difficulty.Int64() != 12345 || ctx.BaseFee.Int64() != 7 || ctx.BlobBaseFee.Int64() != 9 {
		t.Fatal("context big integers alias caller-owned values")
	}
}

func TestNewBitcoinBlockContextRejectsMissingOrInvalidConsensusParameters(t *testing.T) {
	valid := BitcoinBlockContextParams{GasLimit: 1, Difficulty: big.NewInt(0), BaseFee: big.NewInt(0), BlobBaseFee: big.NewInt(0), GetHash: func(uint64) common.Hash { return common.Hash{} }}
	cases := []BitcoinBlockContextParams{ {}, func() BitcoinBlockContextParams { p:=valid; p.GetHash=nil; return p }(), func() BitcoinBlockContextParams { p:=valid; p.BaseFee=big.NewInt(-1); return p }(), func() BitcoinBlockContextParams { p:=valid; p.Difficulty=nil; return p }() }
	for i, p := range cases {
		_, err := NewBitcoinBlockContext(1, 1, p)
		if !errors.Is(err, ErrInvalidBitcoinBlockContext) { t.Fatalf("case %d: error=%v", i, err) }
	}
	if _, err := NewBitcoinBlockContext(1, -1, valid); !errors.Is(err, ErrInvalidBitcoinBlockContext) { t.Fatalf("negative timestamp error=%v", err) }
}
