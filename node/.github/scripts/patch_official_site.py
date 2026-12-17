#!/usr/bin/env python3
from pathlib import Path
import sys
main = Path(sys.argv[1])
source = main.read_text()
old = "//go:embed web/swap.html web/wallet.html"
new = "//go:embed web/index.html web/swap.html web/wallet.html"
if old in source:
    source = source.replace(old, new, 1)
elif new not in source:
    raise SystemExit("expected embed directive not found")
marker = '\tmux.HandleFunc("/swap", func(w http.ResponseWriter, r *http.Request) {'
route = '''\tmux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" { http.NotFound(w, r); return }
		if r.Method != http.MethodGet { http.Error(w, "GET required", http.StatusMethodNotAllowed); return }
		page, err := webFiles.ReadFile("web/index.html")
		if err != nil { http.Error(w, "official portal unavailable", http.StatusInternalServerError); return }
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	})
'''
if 'webFiles.ReadFile("web/index.html")' not in source:
    if marker not in source: raise SystemExit("swap handler insertion point not found")
    source = source.replace(marker, route + marker, 1)
# The Bitcoin Mainnet status endpoint exposes only public chain metadata. Keep
# transaction broadcasting and all other RPC routes behind RPC_AUTH_TOKEN.
auth_old = '\t\t\tif r.URL.Path == "/health" && r.Method == http.MethodGet {'
auth_new = '\t\t\tif (r.URL.Path == "/health" && r.Method == http.MethodGet) || (r.URL.Path == "/api/v1/bitcoin/mainnet/status" && r.Method == http.MethodGet) {'
if auth_old in source:
    source = source.replace(auth_old, auth_new, 1)
elif auth_new not in source:
    raise SystemExit("RPC auth middleware insertion point not found; refusing to patch")
# Surface the sanitized provider/RPC error instead of masking every failure as a generic 503.
# bitcoinrpc.Client redacts the configured token before returning HTTP error details.
status_error_old = '"QuickNode Bitcoin RPC is unavailable"'
if status_error_old in source:
    source = source.replace(status_error_old, 'err.Error()')
else:
    raise SystemExit("QuickNode status error string not found; refusing to build without diagnostic propagation")

main.write_text(source)
print("public read-only Bitcoin Mainnet status route enabled; all transaction RPC remains authenticated")
