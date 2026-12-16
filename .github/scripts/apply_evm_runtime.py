#!/usr/bin/env python3
"""Overlay the reviewed geth EVM execution engine into the materialized V10 node source."""
from pathlib import Path
import shutil
import subprocess
import sys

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
]
target.mkdir(parents=True, exist_ok=True)
for name in files:
    src = source / name
    if not src.is_file():
        raise SystemExit(f"missing reviewed EVM source file: {src}")
    shutil.copyfile(src, target / name)

go_mod = root / "go.mod"
content = go_mod.read_text()
require = "require github.com/ethereum/go-ethereum v1.14.13"
if require not in content:
    if "require (" in content:
        content = content.replace("require (", "require (\n\tgithub.com/ethereum/go-ethereum v1.14.13", 1)
    else:
        content = content.rstrip() + "\n\n" + require + "\n"
    go_mod.write_text(content)

# The overlay adds imports and test dependencies. Reconcile the complete module
# graph and checksums, rather than downloading only the old graph's modules.
subprocess.run(["go", "mod", "tidy"], cwd=root, check=True)
