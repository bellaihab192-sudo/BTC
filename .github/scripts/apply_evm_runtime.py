#!/usr/bin/env python3
"""Overlay the reviewed geth EVM execution engine into the materialized V10 node source."""
from pathlib import Path
import shutil
import subprocess
import sys
import time

repo = Path.cwd()
root = Path(sys.argv[1])
source = repo / "tools/evm-execution-prototype"
target = root / "internal/evm"
files = [
    "runtime.go", "runtime_test.go",
    "consensus_profile.go", "consensus_profile_test.go",
    "signed_transaction.go", "signed_transaction_test.go",
    "block_payload.go", "block_payload_test.go",
    "apply_transaction.go", "apply_transaction_test.go",
    "receipts.go", "receipts_test.go",
    "block_transition.go", "block_transition_test.go",
    "commitment_validation.go", "commitment_validation_test.go",
    "committed_block.go", "committed_block_test.go",
    "bitcoin_block_context.go", "bitcoin_block_context_test.go",
    "snapshot_bundle.go", "snapshot_bundle_test.go",
    "reorg_replay_test.go",
    "state_commit.go", "state_commit_test.go", "state_commit_disk_test.go",
    "state_snapshot.go", "state_snapshot_test.go",
    "state_snapshot_disk_test.go",
    "paired_state_snapshot.go", "paired_state_snapshot_test.go",
    "consensus_snapshot.go", "consensus_snapshot_test.go",
    "consensus_snapshot_open.go", "consensus_snapshot_open_test.go",
    "atomic_journal.go", "atomic_journal_test.go",
    "atomic_journal_prepare.go", "atomic_journal_prepare_test.go",
    "atomic_journal_read_generation.go",
    "atomic_journal_read_generation_test.go",
    "canonical_coordinator.go",
    "canonical_coordinator_test.go",
    "canonical_reorg.go",
]
target.mkdir(parents=True, exist_ok=True)
for name in files:
    src = source / name
    if not src.is_file():
        raise SystemExit(f"missing reviewed EVM source file: {src}")
    shutil.copyfile(src, target / name)

# A reorg fork point must be proven to belong to the committed journal lineage.
journal = target / "atomic_journal.go"
code = journal.read_text()
head_fn = '''func (j *AtomicJournal) readHeadLocked() (string, error) {
	data, err := os.ReadFile(filepath.Join(j.root, "HEAD"))
	if os.IsNotExist(err) { return "", nil }
	if err != nil { return "", err }
	tip := strings.TrimSpace(string(data))
	if !journalHash(tip) { return "", ErrAtomicJournalCorrupt }
	return tip, nil
}
'''
ancestry = head_fn + '''
// isAncestorLocked verifies fork-point membership in the committed journal
// lineage. A syntactically valid hash is not sufficient evidence of ancestry.
func (j *AtomicJournal) isAncestorLocked(ancestor, tip string) (bool, error) {
	if !journalHash(ancestor) || !journalHash(tip) {
		return false, ErrAtomicJournalCorrupt
	}
	seen := make(map[string]struct{})
	for steps := 0; steps < 10_000_000; steps++ {
		if tip == ancestor { return true, nil }
		if _, exists := seen[tip]; exists { return false, ErrAtomicJournalCorrupt }
		seen[tip] = struct{}{}
		data, err := readJournalBounded(filepath.Join(j.root, "generation-"+tip, "record.json"), 64*1024)
		if err != nil { return false, errors.Join(ErrAtomicJournalCorrupt, err) }
		var record AtomicCommitRecord
		if err := json.Unmarshal(data, &record); err != nil || record.Version != 1 || record.NewTip != tip {
			return false, ErrAtomicJournalCorrupt
		}
		if record.ParentTip == "" { return false, nil }
		if !journalHash(record.ParentTip) { return false, ErrAtomicJournalCorrupt }
		tip = record.ParentTip
	}
	return false, ErrAtomicJournalCorrupt
}
'''
if 'func (j *AtomicJournal) isAncestorLocked' not in code:
    if head_fn not in code:
        raise SystemExit("atomic journal HEAD reader did not match reviewed source")
    code = code.replace(head_fn, ancestry, 1)
guard = '''	if current == newTip { return errors.New("new canonical tip already published") }
'''
guard_new = guard + '''	if forkPoint != "" {
		ancestor, ancestryErr := j.isAncestorLocked(forkPoint, current)
		if ancestryErr != nil { return ancestryErr }
		if !ancestor { return errors.New("reorganization fork point is not an ancestor of the current canonical tip") }
	}
'''
if 'j.isAncestorLocked(forkPoint, current)' not in code:
    if guard not in code:
        raise SystemExit("atomic journal commit guard did not match reviewed source")
    code = code.replace(guard, guard_new, 1)
journal.write_text(code)

test_file = target / "atomic_journal_test.go"
tests = test_file.read_text()
old = '''	next := strings.Repeat("6", 64)
	fork := strings.Repeat("7", 64)
	if err := journal.CommitReorgPair(parent, fork, next, big.NewInt(100), big.NewInt(99), []byte("bad"), evm, root, profile); err == nil {
'''
new = '''	next := strings.Repeat("6", 64)
	unrelatedFork := strings.Repeat("7", 64)
	if err := journal.CommitReorgPair(parent, unrelatedFork, next, big.NewInt(100), big.NewInt(101), []byte("bad-fork"), evm, root, profile); err == nil {
		t.Fatal("unrelated fork point was accepted")
	}
	fork := parent
	if err := journal.CommitReorgPair(parent, fork, next, big.NewInt(100), big.NewInt(99), []byte("bad"), evm, root, profile); err == nil {
'''
if 'unrelatedFork :=' not in tests:
    if old not in tests:
        raise SystemExit("atomic journal reorg test did not match reviewed source")
    test_file.write_text(tests.replace(old, new, 1))

go_mod = root / "go.mod"
content = go_mod.read_text()
require = "require github.com/ethereum/go-ethereum v1.14.13"
if require not in content:
    if "require (" in content:
        content = content.replace("require (", "require (\n\tgithub.com/ethereum/go-ethereum v1.14.13", 1)
    else:
        content = content.rstrip() + "\n\n" + require + "\n"
    go_mod.write_text(content)

# Reconcile the complete module graph and checksums after the overlay.
# Keep checksum verification enabled; retry transient proxy/sumdb transport
# failures rather than weakening module integrity with GOSUMDB=off.
for attempt in range(1, 6):
    try:
        subprocess.run(["go", "mod", "tidy"], cwd=root, check=True)
        break
    except subprocess.CalledProcessError:
        if attempt == 5:
            raise
        delay = min(2 ** attempt, 16)
        print(f"go mod tidy failed on attempt {attempt}/5; retrying in {delay}s", flush=True)
        time.sleep(delay)
