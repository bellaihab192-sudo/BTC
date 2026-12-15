package execution

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func signedType2Fixture(t *testing.T, chainID *big.Int) []byte {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	to := common.HexToAddress("0x1000000000000000000000000000000000000001")
	tx := types.NewTx(&types.DynamicFeeTx{
		ChainID: new(big.Int).Set(chainID),
		Nonce: 3,
		GasTipCap: big.NewInt(2_000_000_000),
		GasFeeCap: big.NewInt(30_000_000_000),
		Gas: 100_000,
		To: &to,
		Value: big.NewInt(17),
		Data: []byte{0x01, 0x02},
	})
	signed, err := types.SignTx(tx, types.LatestSignerForChainID(chainID), key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := signed.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestDecodeSignedEIP1559Transaction(t *testing.T) {
	chainID := big.NewInt(1337) // Test fixture only; never a production default.
	raw := signedType2Fixture(t, chainID)
	got, err := DecodeSignedTransaction(raw, chainID)
	if err != nil {
		t.Fatalf("DecodeSignedTransaction: %v", err)
	}
	if got.Tx.Nonce() != 3 || got.Tx.Gas() != 100_000 || got.Tx.Value().Cmp(big.NewInt(17)) != 0 {
		t.Fatalf("decoded transaction fields do not match fixture")
	}
	if got.Sender == (common.Address{}) || got.Hash != got.Tx.Hash() || got.ChainID.Cmp(chainID) != 0 {
		t.Fatalf("sender/hash/chain ID not recovered correctly")
	}
	raw[0] = 0xff
	if got.Raw[0] != types.DynamicFeeTxType {
		t.Fatal("decoder did not retain an owned copy of the raw envelope")
	}
}

func TestDecodeSignedEIP1559RejectsWrongChainID(t *testing.T) {
	raw := signedType2Fixture(t, big.NewInt(1337))
	_, err := DecodeSignedTransaction(raw, big.NewInt(1338))
	if !errors.Is(err, ErrWrongTransactionChainID) {
		t.Fatalf("error = %v, want ErrWrongTransactionChainID", err)
	}
}

func TestDecodeSignedEIP1559RequiresExplicitChainID(t *testing.T) {
	raw := signedType2Fixture(t, big.NewInt(1337))
	_, err := DecodeSignedTransaction(raw, nil)
	if !errors.Is(err, ErrInvalidSignedTransaction) {
		t.Fatalf("error = %v, want ErrInvalidSignedTransaction", err)
	}
}

func TestDecodeSignedEIP1559RejectsUnsupportedType(t *testing.T) {
	_, err := DecodeSignedTransaction([]byte{types.LegacyTxType, 0xc0}, big.NewInt(1337))
	if !errors.Is(err, ErrUnsupportedTransaction) {
		t.Fatalf("error = %v, want ErrUnsupportedTransaction", err)
	}
}
