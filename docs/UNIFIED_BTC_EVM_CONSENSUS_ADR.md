# Unified BTC + EVM Consensus Integration (ADR)

Status: implementation design accepted for the working branch; **not activated on mainnet**.
Branch: `work/unified-btc-evm-consensus`
Related PR: #40

## Verified baseline

- The node source is currently assembled by the Dockerfile from the archive `bitcoin_btc_v29_final_launch_gate.zip`, followed by scripted overlays and the V31 P2P source. The archive name is not a trustworthy version identifier and must not be treated as the active source version.
- The source module declares Go 1.22 and currently has no EVM runtime dependency.
- The canonical `Block` currently commits only the BTC transaction list through its block hash. It has no EVM transaction list, EVM state root, receipts root, gas accounting, or EVM fork rules.
- `Chain.AddBlock` validates BTC UTXOs and AMM consensus state. `ReplayCanonical` rebuilds that same state by replaying blocks. P2P reorganization uses canonical replay.
- Therefore, an EVM JSON-RPC facade or contract deployment endpoint alone would not constitute consensus-integrated EVM.

## Runtime compatibility decision

Use the upstream Go Ethereum library as the first runtime candidate, pinned to tag `v1.14.13` for an initial compatibility spike: its upstream `go.mod` declares Go 1.22. Do not use the current v1.17 line with the existing Go 1.22 builder; its module declares Go 1.25.

Only import library packages (not the `cmd` binaries). Upstream documents library code outside `cmd` as LGPL-3.0 and command binaries as GPL-3.0. Preserve upstream license notices and add the applicable license/attribution files before distribution. This is a technical candidate, not a final legal opinion or a production approval.

The compatibility spike must compile the exact minimal packages needed for EVM execution and state handling in the current Alpine/Docker build, with CGO disabled for the final node. If the dependency graph or required precompiles make this incompatible, stop and evaluate alternatives; do not silently substitute an unmaintained fork.

## Consensus data model (versioned activation)

Do not change Genesis, historical block serialization, existing transaction IDs, or balances.

At a separately reviewed future activation height, introduce a versioned block extension with:
- canonical, ordered EVM transactions;
- EVM transaction root;
- post-execution EVM state root;
- EVM receipts root;
- cumulative gas used and per-block gas limit;
- an explicit EVM ruleset/fork identifier derived from immutable network parameters.

Pre-activation blocks must retain byte-for-byte legacy serialization. Post-activation blocks must reject missing or malformed commitments. No guessed Chain ID: it must be assigned in the network parameters and match the RPC-reported value.

## One atomic canonical transition

Implement one transition function used by mining, peer validation, restart replay, and reorg replay:

1. Validate header identity, timestamp, difficulty, PoW, and BTC coinbase.
2. Create an isolated candidate state from the parent state; do not mutate the active chain.
3. Validate and apply BTC UTXO/AMM transactions in block order.
4. Validate EVM transaction encoding, chain ID, signatures, nonce, intrinsic gas, fee rules, and block gas limit.
5. Execute EVM transactions with deterministic block context and the pinned fork rules. Persist account/storage/code state in the candidate state.
6. Derive transaction, receipt, and post-state roots from canonical encodings; compare every committed root and gas value.
7. Only after all BTC and EVM checks pass, atomically publish the complete candidate state and append the block. On any error, discard the candidate without changing any active BTC or EVM state.

The exact same transition implementation must be called by:
- local block production;
- inbound P2P block validation;
- `ReplayCanonical` during restart;
- competing-chain validation and reorganization.

A reorg must replace the complete derived state (BTC UTXOs, AMM registries/fee ledgers, EVM account/storage/code state, receipts/indexes, and execution metadata), never a partial subset.

## Mandatory tests before activation

- Golden vectors for RLP/typed transaction decoding, signatures, nonce, gas, revert, contract creation, logs, and receipts.
- Deterministic state/receipt roots across independent executions.
- Invalid state root, receipts root, gas total, wrong Chain ID, invalid signature, duplicate nonce, and out-of-gas blocks are rejected.
- A rejected mixed BTC+EVM block leaves every BTC and EVM state component unchanged.
- Restart replay reproduces identical roots.
- Two independent nodes produce/accept identical roots for the same block.
- P2P reorg to a heavier branch restores all BTC and EVM state; reorg failure leaves the old canonical state untouched.
- Historical pre-activation blocks replay byte-for-byte with unchanged Genesis and balances.

## Release gate

Until all tests above pass on the exact Docker-built source tree, keep EVM deployment, token creation, trading, bridge withdrawals, and external mainnet publication disabled. PR #40 remains draft; do not merge or deploy as a substitute for consensus validation.
