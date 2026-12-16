#!/usr/bin/env python3
"""Install native reserve signing routes only when the packaged node lacks them."""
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
    if source.resolve() != destination.resolve():
        shutil.copy2(source, destination)

main = root / "cmd/node/main.go"
content = main.read_text()
required_routes = (
    '"/api/v1/reserve-wallet/import"',
    '"/api/v1/reserve-wallet/status"',
    '"/api/v1/reserve-wallet/sign"',
)
present = [route in content for route in required_routes]

if all(present):
    # Some packaged source revisions already contain the complete handlers.
    # Harden their in-memory key lifetime without registering duplicate paths.
    unlock = """\t\treserveWallet, err := wallet.LoadBrowserBackup(backup, password)
\t\tif err != nil || reserveWallet.Address != core.GenesisReserveAddress {
\t\t\thttp.Error(w, "reserve wallet could not be unlocked", http.StatusUnauthorized)
\t\t\treturn
\t\t}
"""
    replacement = unlock + '\t\tdefer func() { reserveWallet.PrivateKey = "" }()\n'
    if unlock in content and replacement not in content:
        content = content.replace(unlock, replacement, 1)
elif not any(present):
    # Older packaged revisions have no reserve handlers; install them once.
    route_source = repo / "cmd/node/reserve_wallet.go"
    route_destination = root / "cmd/node/reserve_wallet.go"
    if not route_source.is_file():
        raise SystemExit("missing native reserve wallet route implementation")
    route_destination.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(route_source, route_destination)
    anchor = '\tmux := http.NewServeMux()'
    call = anchor + '\n\tregisterNativeReserveWalletRoutes(mux, *data, node, c)'
    if anchor not in content:
        raise SystemExit("HTTP mux initialization anchor missing")
    content = content.replace(anchor, call, 1)
else:
    raise SystemExit("packaged node contains only some native reserve wallet routes; refusing a partial or duplicate registration")

main.write_text(content)
print("native reserve wallet import/status/sign routes installed or verified")
