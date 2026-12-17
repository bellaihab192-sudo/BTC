#!/usr/bin/env python3
"""Apply the isolated BTC CandidateBlock implementation to the Docker-materialized node source."""
from pathlib import Path
import shutil
import sys

repo = Path.cwd()
root = Path(sys.argv[1])
source_root = repo / "internal/core"
target_root = root / "internal/core"
files = ("candidate_block.go", "candidate_block_test.go")

if not (root / "go.mod").is_file() or not (target_root / "types.go").is_file():
    raise SystemExit("materialized node core package is missing; refusing candidate overlay")

for name in files:
    src = source_root / name
    if not src.is_file():
        raise SystemExit(f"missing CandidateBlock source file: {src}")
    target = target_root / name
    target.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(src, target)

print("installed CandidateBlock implementation and tests into materialized node source")
