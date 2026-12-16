# V31 canonical BTC/EVM path audit

Status: SOURCE AUDIT COMPLETE — EVM ACTIVATION BLOCKED — NO CONSENSUS CODE ENABLED.

Audited against the exact materialized source artifact produced by CI run 49914581217
(commit 8d028fbdfbd82f6e1fcfd0ea9bfa557d6ef8a4a8; artifact SHA-256
727689177854bc4fb91a9dd26a2656c22d1e51a5516f6622dba0ec4e9726cc5d).

## Verified source locations

- `internal/core/types.go:1011`: `(*Chain).AddBlock` is the native block admission path.
- `internal/core/types.go:1033 onward`: UTXO and AMM fee maps are copied into local
  candidate maps before transaction validation.
- `internal/core/types.go:1049 onward`: coinbase, native transaction, liquidity and AMM
  transitions are validated against candidate UTXO state.
- `internal/core/types.go` near the end of `AddBlock`: canonical fields are mutated only
  after the native transaction loop succeeds: AMM pool registrations, issued supply,
  fee ledgers, UTXOs, and finally the block list.
- `internal/core/replay.go`: `ReplayCanonical` reconstructs a fresh chain by calling
  `AddBlock` for each block; `ReplaceCanonical` selects only a strictly higher-work replay.
- `internal/store/store.go`: `Load` reconstructs the chain from Genesis and calls
  `AddBlock` for every stored block. It currently has no EVM database or EVM root input.
- `internal/p2p/p2p.go`: peer candidate validation/reorganization uses candidate chains
  and native `AddBlock`; this path also has no EVM state handle.
- `cmd/node/main.go`: owns node startup and reorg callback wiring, but the materialized
  source has no provisioned immutable EVM consensus profile or paired BTC/EVM state owner.

## Atomicity conclusion

The native AddBlock implementation is a useful candidate-state pattern for BTC UTXOs and
fee ledgers, but it does not make a transaction across the BTC JSON store and the separate
Geth trie database. The EVM overlay's `PublishCommittedStateSnapshot` persists trie state
before atomically replacing its own snapshot pointer; it is not a transaction with
`store.Save`, peer branch selection, or the node's in-memory Chain.

Calling the EVM publisher after AddBlock is unsafe: AddBlock has already advanced the
in-memory BTC chain. Calling it before AddBlock is also unsafe: AddBlock can subsequently
reject the BTC block, leaving an orphan EVM generation (even if it is not canonical).
The current implementation therefore correctly retains the fail-closed guard.

## Required integration boundary

Before removing the guard, the node needs one owner/coordinator for a candidate transition.
It must:
1. Replay/validate the native BTC block against a disposable Chain candidate.
2. Resolve the parent EVM trie root from the canonical parent generation and verify the
   immutable profile fingerprint.
3. Execute the bounded ordered EVM payload using a block context derived solely from
   validated BTC consensus data and the frozen profile.
4. Verify state root, transaction root, receipts root, logs bloom, and gas used.
5. Durably write both candidate state generations and a manifest binding parent/new BTC
   tips, BTC snapshot digest, EVM root, EVM descriptor digest, profile fingerprint, and schema.
6. Atomically publish one shared canonical-generation pointer. Startup must follow only that
   pointer; store recovery and P2P reorg must invoke the same replay/coordinator path.
7. Preserve old-generation recovery on injected failures at every write, fsync, rename, and
   pointer-publication boundary.

## Missing consensus inputs — do not invent

The owner-approved Chain ID is pinned as `5166209612270028405`, but the materialized node
does not yet load a complete EVM production profile. Activation height, genesis EVM root,
fork schedule, gas limit, beneficiary, difficulty mapping, base-fee/blob-fee policy, and
BTC BLOCKHASH window semantics must be explicitly provisioned and fingerprinted.

## Current gate

- EVM payload commitment schema: present in the overlay.
- Deterministic EVM transaction decode/execute/commitment verifier: present as isolated code.
- AddBlock EVM fail-closed guard: present.
- EVM state publication: separate-store primitive only.
- AddBlock/P2P/replay/store/startup/reorg shared EVM coordinator: NOT IMPLEMENTED.
- Two independently operated node sync and restart/reorg tests: NOT PASSED.
- Production EVM activation: DISABLED.

Do not merge activation, remove the guard, or deploy an EVM-enabled node until all missing
integration work and release gates are completed on the exact materialized production source.

## Verification performed on the exact materialized source tree

The following commands were run from the extracted artifact source directory:

- `go test ./...` — PASS across all packages (core, store, p2p, wallet, amm,
  bridgejournal, bitcoinrpc, market; cmd/node has no test files).
- `go test -race ./internal/core ./internal/store ./internal/p2p` — PASS.

These results verify the existing native BTC implementation and its current tests only.
They do not verify EVM integration, paired-state crash recovery, or two-node EVM sync:
the materialized source tree contains no EVM package or EVM state handle in these paths.
The EVM activation gate therefore remains closed.
