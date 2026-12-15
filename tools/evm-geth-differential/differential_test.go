package differential

import (
	"encoding/hex"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/core/types"
)

// This is the same independently published Sepolia EIP-1559 envelope used by
// the node's own decoder tests. Keeping this harness in a separate Go module
// ensures the reference parser/recovery implementation is go-ethereum, not
// the node's decoder or its dependencies.
func TestPublishedSepoliaType2VectorWithGeth(t *testing.T) {
	const rawHex = "02f87583aa36a714847735940085174876e8008303000094b0920c523d582040f2bcb1bd7fb1c7c1ecebdb34865af3107a400080c001a03f8ed18cb03ee0fe3fbc3f0a7477a2f68db6ec84450e77e702b82a3f2c873aa4a0205c4f6a16ea8ad13a148cc3105814cd4a6860cd26a771651199c85ccb7c7f0f"
	raw, err := hex.DecodeString(rawHex)
	if err != nil {
		t.Fatal(err)
	}

	var tx types.Transaction
	if err := tx.UnmarshalBinary(raw); err != nil {
		t.Fatalf("go-ethereum rejected published type-2 transaction: %v", err)
	}
	if tx.Type() != types.DynamicFeeTxType {
		t.Fatalf("transaction type = %d, want EIP-1559 type 2", tx.Type())
	}
	wantChainID := big.NewInt(11155111) // Sepolia fixture only.
	if tx.ChainId().Cmp(wantChainID) != 0 {
		t.Fatalf("chain ID = %s, want %s", tx.ChainId(), wantChainID)
	}
	if tx.Nonce() != 20 || tx.Gas() != 196608 {
		t.Fatalf("nonce/gas = %d/%d, want 20/196608", tx.Nonce(), tx.Gas())
	}
	if tx.GasTipCap().Cmp(big.NewInt(2000000000)) != 0 {
		t.Fatalf("tip cap = %s, want 2000000000", tx.GasTipCap())
	}
	if tx.GasFeeCap().Cmp(big.NewInt(100000000000)) != 0 {
		t.Fatalf("fee cap = %s, want 100000000000", tx.GasFeeCap())
	}
	if tx.Value().Cmp(big.NewInt(100000000000000)) != 0 {
		t.Fatalf("value = %s, want 100000000000000", tx.Value())
	}
	wantTo := commonAddress("b0920c523d582040f2bcb1bd7fb1c7c1ecebdb34")
	if tx.To() == nil || *tx.To() != wantTo {
		t.Fatalf("recipient = %v, want %s", tx.To(), wantTo.Hex())
	}
	if len(tx.Data()) != 0 || len(tx.AccessList()) != 0 {
		t.Fatalf("calldata/access list lengths = %d/%d, want 0/0", len(tx.Data()), len(tx.AccessList()))
	}
	if got := tx.Hash().Hex(); got != "0x07bfbeb337e19763a1f74d989dae2953807dcb06822354cfefb16405a11beb93" {
		t.Fatalf("go-ethereum tx hash = %s, want published hash", got)
	}
	sender, err := types.Sender(types.LatestSignerForChainID(wantChainID), &tx)
	if err != nil {
		t.Fatalf("go-ethereum sender recovery failed: %v", err)
	}
	if got := sender.Hex(); got != "0x7e41354afe84800680ceb104c5fc99ecb98a25f0" {
		t.Fatalf("go-ethereum recovered sender = %s, want published sender", got)
	}
	_, _, parity := tx.RawSignatureValues()
	if parity.Cmp(big.NewInt(1)) != 0 {
		t.Fatalf("signature parity = %s, want 1", parity)
	}
}

func commonAddress(s string) [20]byte {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 20 {
		panic("invalid fixed address fixture")
	}
	var out [20]byte
	copy(out[:], b)
	return out
}
