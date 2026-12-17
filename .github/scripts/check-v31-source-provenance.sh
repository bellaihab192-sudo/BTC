#!/usr/bin/env sh
set -eu

fail() {
  printf 'V31 source provenance check failed: %s\n' "$1" >&2
  exit 1
}

[ -f Dockerfile ] || fail "root Dockerfile is missing"
[ -f node/go.mod ] || fail "node/go.mod is missing"
[ -f node/cmd/node/main.go ] || fail "node/cmd/node/main.go is missing"
[ -f node/internal/core/types.go ] || fail "native BTC consensus source is missing"
[ -f node/internal/store/store.go ] || fail "persistent node store source is missing"
[ -f node/internal/p2p/p2p.go ] || fail "P2P source is missing"
[ -f node/internal/evm/runtime.go ] || fail "EVM runtime source is missing"

# The production image must compile the checked-in node/ tree directly.
grep -Eq '^[[:space:]]*COPY[[:space:]]+node/[[:space:]]+\./[[:space:]]*$' Dockerfile ||
  fail "Dockerfile must copy the repository node/ directory directly"

# Reject hidden source overlays and legacy archive extraction in production builds.
if grep -Ein 'bitcoin_btc_v29|\.zip|node-source/|apply_evm_.*\.py|materializ(e|ation)' Dockerfile; then
  fail "Dockerfile references an archive, overlay, or generated source tree"
fi

grep -Eq 'github\.com/ethereum/go-ethereum[[:space:]]+v1\.14\.13' node/go.mod ||
  fail "the pinned Geth dependency is missing from node/go.mod"

printf '%s\n' "V31 source provenance: PASS (Dockerfile builds the checked-in node/ tree; no archive/overlay source path found)"
