#!/usr/bin/env python3
"""Require a shared secret for every non-health HTTP RPC request."""
from pathlib import Path
import sys
root = Path(sys.argv[1])
p = root / "cmd/node/main.go"
s = p.read_text()
if "RPC_AUTH_TOKEN required for non-loopback RPC" not in s:
    s = s.replace('import (\n', 'import (\n\t"crypto/subtle"\n', 1)
    old = '''\tlog.Printf("P2P %s; RPC %s", *listen, *rpc)
\tlog.Fatal(http.ListenAndServe(*rpc, mux))'''
    new = '''\trpcToken := os.Getenv("RPC_AUTH_TOKEN")
\tif rpcToken == "" && !strings.HasPrefix(*rpc, "127.0.0.1:") && !strings.HasPrefix(*rpc, "localhost:") {
\t\tlog.Fatal("RPC_AUTH_TOKEN required for non-loopback RPC")
\t}
\tvar rpcHandler http.Handler = mux
\tif rpcToken != "" {
\t\trpcHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
\t\t\tif r.URL.Path == "/health" && r.Method == http.MethodGet {
\t\t\t\tmux.ServeHTTP(w, r)
\t\t\t\treturn
\t\t\t}
\t\t\tif subtle.ConstantTimeCompare([]byte(r.Header.Get("x-token")), []byte(rpcToken)) != 1 {
\t\t\t\thttp.Error(w, "unauthorized", http.StatusUnauthorized)
\t\t\t\treturn
\t\t\t}
\t\t\tmux.ServeHTTP(w, r)
\t\t})
\t}
\tlog.Printf("P2P %s; RPC %s; authenticated=%t", *listen, *rpc, rpcToken != "")
\tlog.Fatal(http.ListenAndServe(*rpc, rpcHandler))'''
    if old not in s:
        raise SystemExit("RPC server startup anchor not found")
    s = s.replace(old, new, 1)
    p.write_text(s)
print("RPC authentication middleware applied")
