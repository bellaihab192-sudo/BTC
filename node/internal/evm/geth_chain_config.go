package execution

import (
	"math/big"

	"github.com/ethereum/go-ethereum/params"
)

// BuildGethChainConfig translates the already-validated, immutable project
// profile into Geth's execution-rule schedule. It does not choose an activation
// height: the profile must contain the pinned value approved for this network.
// Forks absent from profile v1 remain disabled; in particular Shanghai and
// Cancun are not silently inherited from an upstream Ethereum network config.
func BuildGethChainConfig(profile ConsensusProfile) (*params.ChainConfig, error) {
	if err := profile.Validate(); err != nil {
		return nil, err
	}
	chainID, ok := new(big.Int).SetString(profile.ChainID, 10)
	if !ok {
		return nil, ErrInvalidConsensusProfile
	}
	forkHeight := func(name string) *big.Int {
		for _, fork := range profile.Forks {
			if fork.Name == name {
				return new(big.Int).SetUint64(fork.Height)
			}
		}
		return nil
	}

	return &params.ChainConfig{
		ChainID:             chainID,
		HomesteadBlock:      forkHeight("homestead"),
		EIP150Block:         forkHeight("eip150"),
		EIP155Block:         forkHeight("eip155"),
		EIP158Block:         forkHeight("eip158"),
		ByzantiumBlock:      forkHeight("byzantium"),
		ConstantinopleBlock: forkHeight("constantinople"),
		PetersburgBlock:     forkHeight("petersburg"),
		IstanbulBlock:       forkHeight("istanbul"),
		BerlinBlock:         forkHeight("berlin"),
		LondonBlock:         forkHeight("london"),
		Ethash:              new(params.EthashConfig),
	}, nil
}
