# EVM canonical integration audit — V31/V10 source package

## Result

**EVM mainnet activation is not implemented in this source package.** The approved Chain ID is known, but this package cannot yet validate, execute, persist, synchronize, or reorganize EVM state as part of BTC consensus. Keep EVM-bearing blocks rejected/fail-closed; do not expose an RPC that reports the EVM chain as active.

## Verified source facts

The source package inspected by the BTC node-source workflow contains:

- `internal/core.Block` with only `NetworkID`, `Height`, `Timestamp`, `PrevHash`, `Nonce`, native `Transactions`, and `Hash`. There is no EVM payload or EVM commitment field.
- `internal/core.Chain` with native `Blocks`, `UTXOs`, AMM registries/fee indexes, `Issued`, and `Difficulty`. There is no EVM state root, trie descriptor, profile fingerprint, or EVM generation pointer.
- `Chain.AddBlock` validates native BTC identity, height/linkage, median-past timestamp, block hash, PoW, coinbase/reward, UTXO transactions and native AMM transitions. It has no EVM transition stage.
- `internal/store.Save/Load` serializes the BTC `core.Chain` JSON. `Load` rebuilds native state by replaying BTC blocks; it does not restore or replay an EVM state database.
- P2P block messages carry the native `core.Block`; no separate EVM state snapshot or commitment is synchronized.
- The manifest identifies `btc-mainnet-v10` as `mainnet_genesis_v10_candidate_not_launched`; the release-gate document says NO-GO and identifies unresolved public-network security and operations gates.

## Required canonical transition

Before activation, implement and test a single deterministic transition shared by block admission, peer-chain validation, store recovery, restart, and reorg:

1. Validate the native BTC block and derive its canonical height, timestamp, parent hash, coinbase and BTC block hash.
2. Validate the EVM profile fingerprint against the configured production profile and the approved Chain ID `5166209612270028405`. Reject missing, malformed, or mismatched profile data.
3. Decode a bounded, canonical EVM transaction payload and derive all EVM block context exclusively from BTC consensus data plus the pinned profile.
4. Execute transactions in canonical order against a copy of the parent EVM state; validate gas accounting, receipts, transaction root, state root, and all committed roots.
5. Stage the BTC-derived UTXO/AMM state and EVM state under one generation manifest. The manifest must bind the BTC tip/hash, EVM root, profile fingerprint, schema versions, and snapshot/trie descriptor.
6. Durably write both sides, then atomically publish one generation pointer. Recovery must select either the previous complete generation or the new complete generation, never a mixed BTC/EVM state.
7. Make P2P sync/reorg use the same transition and verify the same generation commitments. Reorg rollback must restore both state machines together.
8. Add crash-injection tests at every write/publish boundary, invalid payload tests, deterministic replay tests, two-process EVM sync tests, and reorg tests.

## Production inputs still not defined

The Chain ID alone does not define a consensus profile. Production values still need an explicit reviewed decision for activation height, genesis EVM state root, gas limit, coinbase, difficulty mapping, base-fee policy, blob-fee policy, BLOCKHASH window semantics, and the exact fork schedule. Do not copy values from prototype test fixtures.

## Release rule

This document is an implementation audit, not an activation. No production EVM profile is fabricated here. Do not merge/deploy an EVM activation until the canonical transition, durable atomic generation protocol, restart/reorg/P2P tests, and security review pass.
