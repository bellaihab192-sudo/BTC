# V31 EVM integration: source and atomicity review

Status: REVIEW FINDINGS — NOT ACTIVATED; no consensus or production files changed by this review.

## Confirmed build provenance

The V31 Dockerfile extracts `bitcoin_btc_v29_final_launch_gate.zip`, applies Python overlays, and builds `./cmd/node`. PR #49 records that the extracted engine identifies itself as `btc-mainnet-v10`. The EVM overlay is therefore an overlay on the packaged V10 source, not proof of a native V31 consensus engine.

## Critical atomicity finding

`tools/evm-execution-prototype/paired_state_snapshot.go` currently calls `PersistStateSnapshot` and then `PublishSnapshot`. Its own comment states that the trie commit is not a cross-database transaction and that the helper is intended to be called only after native BTC consensus accepts the candidate block.

This ordering is not sufficient for canonical BTC+EVM acceptance: if the BTC canonical state is already mutated and EVM bundle publication fails, the node can expose BTC at the new tip while EVM remains at the old CURRENT generation. The inverse ordering also cannot be made safe by simply moving the call earlier, because CURRENT and the native store do not share a transaction.

**Decision:** do not wire `PublishCommittedStateSnapshot` into `AddBlock` as-is, and do not remove the fail-closed EVM guard.

## Required integration design

1. Refactor native BTC block validation to produce a disposable candidate state without mutating the live chain or store.
2. Execute EVM deterministically against the candidate parent root and immutable, fully populated production profile.
3. Persist immutable BTC and EVM generations plus a manifest binding parent tip, new tip, BTC digest, EVM root/descriptor digest, profile fingerprint, and schema versions.
4. Use one durable journal/commit record as the sole canonical publication point for both state domains. Startup must recover by that record only; neither the native store's independent tip nor an EVM-only CURRENT pointer may independently declare canonicality.
5. Make AddBlock, peer replay, store recovery, restart verification, and reorg replay call the same candidate transition and commit coordinator.
6. Inject failures before/after every write, fsync, rename, and commit-record update. Assert that restart observes either the complete old generation or complete new generation, never mixed tips.
7. Preserve legacy blocks and genesis byte-for-byte when the EVM payload is absent.

## Additional implementation gates

- The production profile is incomplete until activation height, genesis EVM root, fork schedule, gas limit, fee policy, blob policy, beneficiary, difficulty mapping, and BLOCKHASH semantics are explicitly approved and fingerprinted.
- Validate that every Docker overlay is idempotent and that the exact materialized source is the source tested by CI.
- Run two independent nodes through EVM-bearing block propagation, invalid commitment rejection, heavier-branch reorg, and restart/replay before considering activation.

## Release boundary

No Genesis changes, issuance, user balance changes, RPC activation, deposits, withdrawals, token deployment, or mainnet deployment are authorized by this review. Keep EVM-bearing blocks fail-closed until all gates above pass.
