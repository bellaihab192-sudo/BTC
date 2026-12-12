package core

import (
	"errors"
	"fmt"
)

// ReplayCanonical rebuilds all consensus-derived state from a candidate canonical
// block sequence. Nodes should use it when evaluating a competing branch or
// recovering after a reorganization; mutable indexes and AMM snapshots are never
// treated as authoritative inputs.
func ReplayCanonical(blocks []Block, difficulty int) (*Chain, error) {
	if len(blocks) == 0 {
		return nil, errors.New("canonical history is empty")
	}
	fresh := NewGenesis(difficulty)
	genesis := blocks[0]
	if genesis.NetworkID != NetworkID || genesis.Height != 0 ||
		genesis.PrevHash != fresh.Blocks[0].PrevHash ||
		genesis.Hash != fresh.Blocks[0].Hash || blockHash(genesis) != fresh.Blocks[0].Hash ||
		len(genesis.Transactions) != 0 {
		return nil, errors.New("candidate history has incompatible genesis")
	}
	for i := 1; i < len(blocks); i++ {
		if err := fresh.AddBlock(blocks[i]); err != nil {
			return nil, fmt.Errorf("replay block %d: %w", i, err)
		}
	}
	return fresh, nil
}

// ReplaceCanonical evaluates a complete competing history and only returns the
// rebuilt chain after every block passes consensus. Callers must compare cumulative
// work before adopting the returned candidate as the active chain.
func ReplaceCanonical(current *Chain, candidate []Block) (*Chain, error) {
	if current == nil {
		return nil, errors.New("current chain is nil")
	}
	rebuilt, err := ReplayCanonical(candidate, current.Difficulty)
	if err != nil {
		return nil, err
	}
	if rebuilt.ChainWork().Cmp(current.ChainWork()) <= 0 {
		return nil, errors.New("candidate chain does not have strictly greater cumulative work")
	}
	return rebuilt, nil
}
