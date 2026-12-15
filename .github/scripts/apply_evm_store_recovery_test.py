#!/usr/bin/env python3
"""Overlay the node-store EVM restart fail-closed regression test."""
from pathlib import Path
import shutil
import sys

repo = Path.cwd()
root = Path(sys.argv[1])
source = repo / "tools/evm-execution-prototype/store_load_evm_guard_test.go"
target = root / "internal/store/store_load_evm_guard_test.go"
if not source.is_file():
    raise SystemExit(f"missing store recovery regression test: {source}")
target.parent.mkdir(parents=True, exist_ok=True)
shutil.copyfile(source, target)
print("installed node store EVM replay fail-closed regression test")
