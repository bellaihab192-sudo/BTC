#!/usr/bin/env python3
"""Copy the reviewed GROSS CHAIN journal into the packaged Go node and wire read-only APIs."""
from pathlib import Path
import shutil,sys
root=Path(sys.argv[1]).resolve()
repo=Path(__file__).resolve().parents[2]
src=repo/"bridgejournal"
dst=root/"internal/bridgejournal"
if not (src/"journal.go").is_file() or not (src/"journal_test.go").is_file():
 raise SystemExit("GROSS CHAIN journal source files are missing")
dst.mkdir(parents=True,exist_ok=True)
shutil.copy2(src/"journal.go",dst/"journal.go")
shutil.copy2(src/"journal_test.go",dst/"journal_test.go")
main=root/"cmd/node/main.go"
s=main.read_text()
imp='\t"bitcoin-core-v3/internal/amm"'
if '"bitcoin-core-v3/internal/bridgejournal"' not in s:
 if imp not in s: raise SystemExit("node import anchor missing")
 s=s.replace(imp,imp+'\n\t"bitcoin-core-v3/internal/bridgejournal"',1)
anchor='\tmux := http.NewServeMux()'
init='''\tjournal, err := bridgejournal.Open(filepath.Join(*data, "gross-chain-journal.json"), core.NetworkID, c.Blocks[0].Hash)
\tif err != nil { log.Fatalf("open GROSS CHAIN event journal: %v", err) }
'''
if 'bridgejournal.Open(' not in s:
 if anchor not in s: raise SystemExit("HTTP mux anchor missing")
 s=s.replace(anchor,init+anchor,1)
anchor='\tmux.HandleFunc("/api/v1/amm/pools",'
handlers='''\tmux.HandleFunc("/api/v1/gross-chain/status", func(w http.ResponseWriter, r *http.Request) {
\t\tw.Header().Set("Content-Type", "application/json")
\t\tw.Header().Set("Cache-Control", "no-store")
\t\tif r.Method != http.MethodGet { http.Error(w, "GET required", http.StatusMethodNotAllowed); return }
\t\t_ = json.NewEncoder(w).Encode(journal.Status())
\t})
\tmux.HandleFunc("/api/v1/gross-chain/events", func(w http.ResponseWriter, r *http.Request) {
\t\tw.Header().Set("Content-Type", "application/json")
\t\tw.Header().Set("Cache-Control", "no-store")
\t\tif r.Method != http.MethodGet { http.Error(w, "GET required", http.StatusMethodNotAllowed); return }
\t\tevents, err := journal.Events()
\t\tif err != nil { http.Error(w, "journal unavailable", http.StatusInternalServerError); return }
\t\t_ = json.NewEncoder(w).Encode(map[string]any{"events": events, "count": len(events), "execution_enabled": false})
\t})
'''
if '"/api/v1/gross-chain/events"' not in s:
 if anchor not in s: raise SystemExit("API insertion anchor missing")
 s=s.replace(anchor,handlers+anchor,1)
main.write_text(s)
