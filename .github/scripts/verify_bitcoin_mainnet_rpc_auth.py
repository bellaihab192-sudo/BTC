#!/usr/bin/env python3
"""Fail the packaged-node build if Bitcoin Mainnet broadcast bypasses RPC auth."""
from pathlib import Path
import re
import sys

main = Path(sys.argv[1])
source = main.read_text()
start = source.find("rpcHandler = http.HandlerFunc")
if start < 0:
    raise SystemExit("RPC auth middleware not found")
end = source.find("\n\t\t})", start)
if end < 0:
    raise SystemExit("RPC auth middleware block is incomplete")
middleware = source[start:end]

# Public routes are limited to health and read-only Bitcoin Mainnet status.
if 'r.URL.Path == "/api/v1/bitcoin/mainnet/broadcast"' in middleware:
    raise SystemExit("SECURITY FAILURE: broadcast route is exempted from RPC authentication")
if not re.search(r'r\.URL\.Path == "/api/v1/bitcoin/mainnet/status"\s*&&\s*r\.Method == http\.MethodGet', middleware):
    raise SystemExit("read-only Bitcoin Mainnet status route is not explicitly allowlisted")
if not re.search(r'r\.URL\.Path == "/health"\s*&&\s*r\.Method == http\.MethodGet', middleware):
    raise SystemExit("health route is not explicitly allowlisted")
compare = middleware.find("subtle.ConstantTimeCompare")
unauthorized = middleware.find("http.StatusUnauthorized")
dispatch = middleware.rfind("mux.ServeHTTP")
if min(compare, unauthorized, dispatch) < 0 or not (compare < unauthorized < dispatch):
    raise SystemExit("RPC token comparison/401 rejection is missing or ordered incorrectly")
if "x-token" not in middleware:
    raise SystemExit("RPC x-token header check is missing")
print("PASS: broadcast remains behind constant-time RPC_AUTH_TOKEN validation; only GET status and GET health are public")
