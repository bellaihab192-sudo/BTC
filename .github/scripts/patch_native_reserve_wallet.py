#!/usr/bin/env python3
"""Install native BTC reserve wallet RPC into the packaged node source."""
from pathlib import Path
import shutil
import sys

root = Path(sys.argv[1]).resolve()
repo = Path(__file__).resolve().parents[2]

for relative in (
    "internal/wallet/browser_backup.go",
    "internal/wallet/browser_backup_test.go",
):
    source = repo / relative
    destination = root / relative
    if not source.is_file():
        raise SystemExit(f"missing native wallet source: {relative}")
    destination.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(source, destination)

route_source = repo / "cmd/node/reserve_wallet.go"
route_destination = root / "cmd/node/reserve_wallet.go"
if not route_source.is_file():
    raise SystemExit("missing native reserve wallet RPC source")
shutil.copy2(route_source, route_destination)

main = root / "cmd/node/main.go"
content = main.read_text()
anchor = '\tmux := http.NewServeMux()'
call = anchor + '\n\tregisterNativeReserveWalletRoutes(mux, *data, node, c)'
if "registerNativeReserveWalletRoutes(mux, *data, node, c)" not in content:
    if anchor not in content:
        raise SystemExit("HTTP mux initialization anchor missing")
    content = content.replace(anchor, call, 1)
main.write_text(content)
print("native reserve wallet import/status/sign RPC installed")
