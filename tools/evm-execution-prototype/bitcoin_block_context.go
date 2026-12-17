package execution

import (
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	gethcore "github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/vm"
)

var ErrInvalidBitcoinBlockContext = errors.New("invalid Bitcoin-derived EVM block context")

// BitcoinBlockContextParams contains consensus-selected values that cannot be
// inferred safely from a BTC header alone. The caller must obtain these from a
// reviewed fork/activation specification. GetHash must return the canonical
// BTC block hash for a prior height and zero for unavailable/out-of-range data.
type BitcoinBlockContextParams struct {
	GasLimit    uint64
	Coinbase    common.Address
	Difficulty  *big.Int
	BaseFee     *big.Int
	BlobBaseFee *big.Int
	GetHash     func(uint64) common.Hash
}

// NewBitcoinBlockContext maps only the validated BTC block height and timestamp
// automatically. Fee market, gas limit, beneficiary, difficulty and BLOCKHASH
// lookup remain explicit inputs. Random is nil: this PoW adapter does not
// invent PREVRANDAO semantics.
func NewBitcoinBlockContext(
	btcHeight uint64,
	btcTimestamp int64,
	params BitcoinBlockContextParams,
) (vm.BlockContext, error) {
	if btcTimestamp < 0 || params.GasLimit == 0 ||
		params.Difficulty == nil || params.Difficulty.Sign() < 0 ||
		params.BaseFee == nil || params.BaseFee.Sign() < 0 ||
		params.BlobBaseFee == nil || params.BlobBaseFee.Sign() < 0 ||
		params.GetHash == nil {
		return vm.BlockContext{}, ErrInvalidBitcoinBlockContext
	}
	difficulty := new(big.Int).Set(params.Difficulty)
	baseFee := new(big.Int).Set(params.BaseFee)
	blobBaseFee := new(big.Int).Set(params.BlobBaseFee)
	return vm.BlockContext{
		CanTransfer: gethcore.CanTransfer,
		Transfer: gethcore.Transfer,
		GetHash: params.GetHash,
		Coinbase: params.Coinbase,
		GasLimit: params.GasLimit,
		BlockNumber: new(big.Int).SetUint64(btcHeight),
		Time: uint64(btcTimestamp),
		Difficulty: difficulty,
		BaseFee: baseFee,
		BlobBaseFee: blobBaseFee,
		Random: nil,
	}, nil
}
