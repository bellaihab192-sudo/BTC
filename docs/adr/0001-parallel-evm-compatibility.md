# ADR-0001: Parallel EVM Compatibility for Bitcoin Mainnet V31

- Status: Proposed; not activated
- Scope: protocol architecture only
- Base: `v31-two-node-integration-gate`
- Safety: no production deployment, no balance mutation, no transaction broadcast, no trading or withdrawal enablement

## Context

The current node's native transaction model is UTXO-based. Native addresses are derived from Ed25519 public keys and use the `btc` prefix. Native transaction validation verifies Ed25519 signatures and requires native output addresses to use that prefix.

An EVM wallet address such as `0x...` is not a native UTXO address. Accepting that string in the website validator would not make the consensus engine capable of validating EVM signatures, account nonces, gas, contract execution, receipts, or EVM state.

The inspected node source also contains a development AMM engine whose own source comment says it is in-memory and not connected to block consensus or persisted UTXOs. Therefore EVM work must not be represented as live swaps, bridge backing, or funded liquidity.

## Decision

If EVM compatibility is implemented, add it as a parallel, consensus-defined execution domain. Do not replace or reinterpret the existing UTXO/Ed25519 transaction format.

The implementation must provide all of the following before activation:

1. **Separate account state**: EVM account balances, nonces, code, and storage, maintained deterministically and persisted with the canonical chain state.
2. **Signature rules**: secp256k1 transaction signature recovery and strict chain-ID replay protection, without weakening native Ed25519 verification.
3. **Transaction model**: typed EVM transactions with nonce, gas limit, fee fields, value, calldata, and deterministic validation.
4. **Execution**: a deterministic EVM implementation with explicit fork rules, gas accounting, revert behavior, logs, and receipts.
5. **Consensus commitment**: a deterministic EVM state root and receipt root committed into each activated block. All nodes must derive identical roots from the same parent state and ordered transactions.
6. **Persistence and recovery**: atomic state updates, crash recovery, snapshot/replay rules, and correct rollback/re-execution on chain reorganization.
7. **P2P and mempool**: protocol-versioned propagation, independent EVM transaction validation, nonce conflict handling, and deterministic block ordering rules.
8. **RPC**: implement and test the required EVM JSON-RPC methods, including `eth_chainId`, `eth_getBalance`, `eth_getTransactionCount`, `eth_call`, `eth_estimateGas`, `eth_sendRawTransaction`, block/receipt queries, and logs.
9. **Wallet integration**: show native `btc...` and EVM `0x...` accounts as distinct address types. Never pass an EVM address to native UTXO output validation.
10. **Cross-node conformance**: two independent nodes must execute identical EVM test vectors and agree on block hash, EVM state root, receipts, and post-reorg state.

## Chain identity and activation

- Do not rename the existing `NetworkID`, alter genesis, or change historical block serialization as an incidental part of adding EVM support.
- Define a distinct EVM chain ID and an explicit protocol activation rule (activation height or equivalent consensus-enforced fork rule).
- The activation rule, execution fork schedule, and state-root commitment must be identical on every participating node.
- Any change that affects block validity requires a coordinated protocol upgrade and a tested rollback/recovery plan.
- The display name may be shown as **Bitcoin Mainnet**, but display naming must not silently rewrite consensus identity.

## Binance Web3 address behavior

A Binance Web3 `0x...` address can only receive assets through the EVM account domain after the EVM domain is implemented and activated. It must not be accepted as a native UTXO destination merely by relaxing the frontend regular expression.

An EVM address on this chain is not automatically the same asset, balance, or custody claim as BTC on Bitcoin Mainnet or on external Bitcoin. Cross-chain transfers require a separately specified and independently verified bridge/custody protocol.

## Required test gates

- Native UTXO/Ed25519 regression suite remains unchanged and passes.
- EVM transaction signature, chain-ID replay protection, nonce, gas, revert, and contract-storage vectors pass.
- Invalid EVM transactions are rejected identically by all nodes.
- Two-node block production and synchronization produce identical EVM state and receipt roots.
- Reorganization tests restore both native UTXO state and EVM account/storage state exactly.
- Restart/replay tests produce byte-identical state roots.
- RPC tests prove that returned balances, receipts, and logs come from canonical persisted state.
- No external value movement is enabled as part of these tests.

## Explicit non-goals

This ADR does not implement EVM execution, add a Binance network configuration, create or fund a bridge, prove reserve backing, enable AMM swaps, or authorize deposits, trading, or withdrawals. Those require separate implementation and evidence.

## Acceptance condition

This proposal may move to implementation only after the V31 source baseline and deployed binary are reconciled, the actual branch/commit is pinned, and the existing two-node P2P gate is reproducible from that exact source. Production activation requires a separately reviewed hard-fork plan and explicit operator approval.
