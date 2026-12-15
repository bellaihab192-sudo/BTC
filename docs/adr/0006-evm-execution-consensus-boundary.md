# ADR 0006: EVM execution and Bitcoin block-consensus boundary

- Status: proposed; not activated
- Scope: architecture only
- Depends on: ADR 0004 (transaction envelope), ADR 0005 (transaction-pool foundation)

## Context observed in the current candidate source

The current candidate node is a Bitcoin-style UTXO chain. Its `Block` commits to the native transaction list and the existing header fields through `blockHash`. `Chain.AddBlock` validates proof of work, native coinbase rules, UTXO spends, and consensus-derived AMM state. `ReplayCanonical` reconstructs canonical state from the block sequence.

The EVM work currently present is limited to EIP-1559 type-2 envelope decoding, sender recovery, a bounded pending-transaction pool, reorg revalidation, and durable pending-envelope snapshots. The pool recovery API is explicit and is not wired into node startup. There is no EVM bytecode execution, account-state database, receipt generation, EVM block commitment, or EVM consensus validation in the candidate node.

## Decision

Do not treat the EVM transaction decoder or txpool as an EVM-enabled chain. EVM execution may become part of this Bitcoin chain only through a separately versioned consensus upgrade. Native BTC remains the original UTXO asset; adding EVM must not silently turn it into an ERC-20 token or alter native UTXO ownership and spend rules.

The future block extension should be represented as one optional, versioned commitment object, omitted entirely before activation. Conceptual fields:

- commitment version;
- ordered EIP-1559 raw transaction envelopes;
- EVM state root;
- EVM receipts root;
- block gas limit and gas used;
- EIP-1559 base fee;
- receipts/log commitment data required by the selected execution specification.

The exact wire type and serialization are not approved by this ADR. The implementation must preserve the byte-for-byte serialization and hash of every existing block when the optional EVM commitment is absent. This must be demonstrated by a regression test against the current genesis hash and historical block hashes before any block-structure change is proposed.

## Consensus requirements before implementation

1. **Immutable activation identity.** The production EVM Chain ID, activation height, execution-spec fork schedule, and network configuration must be explicitly approved and pinned. No fixture Chain ID (including 1337 or Sepolia 11155111) may become a production default.
2. **Deterministic execution.** Every validating node must execute the same ordered transaction envelopes against the same parent EVM state using one pinned execution-spec revision, gas schedule, precompile set, fee rules, and deterministic state-trie format. No host clock, network call, random value, or local configuration may influence execution.
3. **State transition.** A block is valid only when transaction signatures, sender nonces, balances, intrinsic gas, block gas, base fee, execution results, receipts, and resulting state/receipt roots all match independently recomputed values.
4. **Separate asset accounting.** EVM account balances and fee accounting are a separate state domain. They must not create or spend native BTC UTXOs. Any conversion or representation of native BTC on EVM requires a separately specified, collateralized lock/mint/burn bridge and is not implied by EVM activation.
5. **Canonical persistence.** EVM state databases and indexes are caches. Canonical state must be reconstructible from genesis plus the canonical block sequence, including after restart and reorganization. Orphaned receipts and logs must be removed from canonical indexes.
6. **P2P compatibility.** Block and transaction relay must advertise protocol capability and reject post-activation blocks that omit or misstate the EVM commitment. Nodes that do not implement the activation rules must not continue validating the upgraded chain.
7. **RPC honesty.** `eth_chainId`, account, transaction, receipt, and log RPCs must not be exposed as production-ready until the same consensus state is being served. No endpoint may report a made-up Chain ID or claim a transaction is confirmed before canonical inclusion.
8. **Resource bounds.** Execution time, block gas, transaction bytes, state growth, receipt/log bytes, and historical replay must have explicit consensus limits and denial-of-service tests.

## Required validation gates

- Preserve current genesis and pre-activation block hashes byte-for-byte.
- Differentially execute signed and unsigned EIP-1559 fixtures against an independent Ethereum client pinned to the same execution-spec fork.
- Compare sender, nonce, fee accounting, gas used, status, logs, receipts, and post-state roots—not merely transaction decoding.
- Run two independent nodes through identical blocks and compare EVM roots and receipts.
- Test invalid state roots, invalid receipts roots, wrong Chain ID, invalid nonce/balance, out-of-gas, reverted execution, duplicate transactions, reorgs, restart/replay, and corrupted state cache.
- Fuzz the block commitment decoder and execution boundary.
- Keep all activation and production deployment controls closed until every gate passes.

## Explicit non-goals

This ADR does not choose a production Chain ID, activation height, EVM fork schedule, gas limit, base-fee parameters, state-trie format, or precompile set. It does not alter Genesis, native BTC supply, UTXOs, reserve allocations, wallet balances, or Bitcoin proof-of-work. It does not enable token issuance, swaps, bridge settlement, staking, trading, or withdrawals. It does not authorize a Railway deployment or a merge.
