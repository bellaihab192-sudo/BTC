#!/usr/bin/env python3
"""Wire the same EVM consensus callback into durable replay and P2P branch replay."""
from pathlib import Path
import sys

root = Path(sys.argv[1])

store = root / "internal/store/store.go"
s = store.read_text()
old = "func Load(path string, difficulty int) (*core.Chain, error) {\n"
new = """func Load(path string, difficulty int) (*core.Chain, error) {
	return LoadWithEVM(path, difficulty, nil)
}

// LoadWithEVM rebuilds canonical BTC state from genesis and routes every
// historical block through the supplied deterministic EVM validator. A nil
// validator intentionally preserves fail-closed behavior for EVM commitments.
func LoadWithEVM(path string, difficulty int, validateEVM func(core.Block, *core.Chain) error) (*core.Chain, error) {
"""
if "func LoadWithEVM(" not in s:
    if s.count(old) != 1:
        raise SystemExit("store.Load anchor missing; refusing partial patch")
    s = s.replace(old, new, 1)
    old_loop = "if e := rebuilt.AddBlock(block); e != nil {"
    if s.count(old_loop) != 1:
        raise SystemExit("store replay loop anchor missing")
    s = s.replace(old_loop, "if e := rebuilt.AddBlockWithEVM(block, validateEVM); e != nil {", 1)
    store.write_text(s)

p2p = root / "internal/p2p/p2p.go"
s = p2p.read_text()
if "EVMValidator func(core.Block, *core.Chain) error" not in s:
    old = "OnReorg       func(orphaned, attached []core.Transaction)\n"
    new = """OnReorg       func(orphaned, attached []core.Transaction)
	// EVMValidator deterministically validates every block during peer replay.
	// It must not publish canonical state or perform external side effects.
	EVMValidator func(core.Block, *core.Chain) error
"""
    if s.count(old) != 1:
        raise SystemExit("P2P Node callback anchor missing")
    s = s.replace(old, new, 1)
old = "old := n.Chain\n\tcandidate, err := core.ReplayCanonical(remote.Blocks, old.Difficulty)"
new = "old := n.Chain\n\tvalidateEVM := n.EVMValidator\n\tcandidate, err := core.ReplayCanonicalWithEVM(remote.Blocks, old.Difficulty, validateEVM)"
if "ReplayCanonicalWithEVM(remote.Blocks" not in s:
    if s.count(old) != 1:
        raise SystemExit("P2P canonical replay anchor missing")
    s = s.replace(old, new, 1)
    p2p.write_text(s)

test = root / "internal/store/store_load_evm_guard_test.go"
t = test.read_text()
if "TestLoadWithEVMUsesValidatorForEveryReplayedBlock" not in t:
    t += """
func TestLoadWithEVMUsesValidatorForEveryReplayedBlock(t *testing.T) {
	chain := core.NewGenesis(1)
	if _, err := chain.Mine("btc-store-replay", nil); err != nil { t.Fatal(err) }
	path := filepath.Join(t.TempDir(), "chain.json")
	if err := Save(path, chain); err != nil { t.Fatal(err) }
	calls := 0
	loaded, err := LoadWithEVM(path, 1, func(block core.Block, candidate *core.Chain) error {
		calls++
		if candidate.Blocks[len(candidate.Blocks)-1].Hash != block.Hash { t.Fatal("validator did not receive post-block candidate") }
		return nil
	})
	if err != nil { t.Fatal(err) }
	if calls != 1 { t.Fatalf("expected one EVM validation callback, got %d", calls) }
	if len(loaded.Blocks) != 2 { t.Fatalf("expected height 1 after replay, got %d blocks", len(loaded.Blocks)) }
}
"""
    test.write_text(t)

test = root / "internal/p2p/p2p_test.go"
t = test.read_text()
if "TestPeerReplayUsesEVMValidatorAndRejectsBeforeAdoption" not in t:
    t += """
func TestPeerReplayUsesEVMValidatorAndRejectsBeforeAdoption(t *testing.T) {
	local := core.NewGenesis(1)
	remote := core.NewGenesis(1)
	if _, err := remote.Mine("btc-peer-evm", nil); err != nil { t.Fatal(err) }
	n := New("127.0.0.1:0", local, nil)
	called := 0
	wantErr := errors.New("EVM replay rejected by test validator")
	n.EVMValidator = func(block core.Block, candidate *core.Chain) error {
		called++
		if candidate.Blocks[len(candidate.Blocks)-1].Hash != block.Hash { t.Fatal("validator did not receive replay candidate") }
		return wantErr
	}
	if err := n.acceptChain(remote); err == nil { t.Fatal("peer chain accepted despite EVM validator rejection") }
	if called != 1 { t.Fatalf("expected EVM validator once, got %d", called) }
	if len(local.Blocks) != 1 { t.Fatal("rejected peer branch mutated canonical chain") }
}
"""
    test.write_text(t)
print("installed EVM-aware durable and peer replay hooks")
