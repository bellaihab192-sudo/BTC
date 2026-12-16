#!/usr/bin/env python3
"""Install the encrypted browser-wallet decoder and verify packaged native reserve routes."""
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

main = root / "cmd/node/main.go"
content = main.read_text()
required_routes = (
    '"/api/v1/reserve-wallet/import"',
    '"/api/v1/reserve-wallet/status"',
    '"/api/v1/reserve-wallet/sign"',
)
missing = [route for route in required_routes if route not in content]
if missing:
    raise SystemExit(f"packaged node is missing native reserve wallet routes: {missing}")

unlock = """\t\treserveWallet, err := wallet.LoadBrowserBackup(backup, password)
\t\tif err != nil || reserveWallet.Address != core.GenesisReserveAddress {
\t\t\thttp.Error(w, "reserve wallet could not be unlocked", http.StatusUnauthorized)
\t\t\treturn
\t\t}
"""
replacement = unlock + '\t\tdefer func() { reserveWallet.PrivateKey = "" }()\n'
if unlock in content and replacement not in content:
    content = content.replace(unlock, replacement, 1)
main.write_text(content)
print("native reserve wallet routes verified; encrypted backup decoder installed")
