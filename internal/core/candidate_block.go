package core

import (
	"encoding/json"
	"errors"
	"fmt"
)

// CandidateBlock validates and applies a block to an isolated copy of the
// canonical chain. The receiver remains unchanged on both success and failure.
// The returned candidate is not canonical until the caller explicitly commits it.
func (c *Chain) CandidateBlock(b Block) (*Chain, error) {
	if c == nil || len(c.Blocks) == 0 {
		return nil, errors.New("cannot build candidate from empty chain")
	}
	encoded, err := json.Marshal(c)
	if err != nil {
		return nil, fmt.Errorf("clone canonical chain: %w", err)
	}
	var candidate Chain
	if err := json.Unmarshal(encoded, &candidate); err != nil {
		return nil, fmt.Errorf("decode candidate chain: %w", err)
	}
	if err := candidate.AddBlock(b); err != nil {
		return nil, err
	}
	return &candidate, nil
}
