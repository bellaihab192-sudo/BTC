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
main.write_text(source)
print("official BTC portal route and embedded homepage patched")
