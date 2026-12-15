# ADR-0003: EVM execution implementation plan for Bitcoin Mainnet

- Status: Proposed implementation specification; not implemented or activated
- Base source: V31 integration-gate commit `f4d574df615d26efda2c61b292cbaabd1a83b21d`
- Target network display name: **Bitcoin Mainnet**
- Production changes: none

## Goal

Add an Ethereum-compatible execution domain alongside the existing native UTXO domain. Preserve native BTC transaction validation, native addresses, genesis identity, and historical block encoding. EVM compatibility must be a consensus feature, not a wallet-only address parser or an external deposit observer.

## Decisions required before code can affect consensus

1. **EVM chain ID:** do not select a value by guess. Check the public chain-ID registry and existing deployments, then record the selected integer in a separate reviewed network-identity ADR and genesis/network configuration. The ID is immutable after activation.
2. **Activation:** define a future activation height and protocol version. Before activation, nodes reject EVM transactions and do not create EVM state. Never activate by a mutable runtime environment flag.
3. **Execution fork:** select and pin an exact Ethereum hard-fork ruleset and implementation version. All nodes must execute identical opcode, precompile, gas, and transaction semantics.
4. **Gas asset:** proposed model is native BTC as the EVM domain's gas currency, held in the EVM account ledger. This does not create an ERC-20 contract and does not make EVM balances spendable native UTXOs. Issuance, transfer, fee, and conversion rules require a separate consensus specification.
5. **State commitment:** every activated block commits deterministic EVM state and receipt roots. The block header format and hashing impact must be versioned and tested before activation.

## Execution architecture

Keep the EVM subsystem isolated from native UTXO validation:

- `internal/evm/types`: typed transaction envelope, access list, chain ID, sender, nonce, gas limit, fee caps, value, and calldata.
- `internal/evm/txpool`: signature/chain-ID/nonce/fee validation, per-sender nonce queues, replacement rules, bounded memory, and deterministic block selection.
- `internal/evm/state`: account nonce, balance, code hash/code, storage trie, state snapshots, and deterministic root calculation.
- `internal/evm/executor`: pinned EVM interpreter, fork configuration, gas accounting, intrinsic gas, revert semantics, logs, and receipts.
- `internal/evm/consensus`: ordered execution during block validation, state-root and receipt-root verification, and atomic commit/rollback hooks.
- `internal/evm/rpc`: chain ID, account balance/nonce, call/estimate, raw transaction submission, block/transaction/receipt queries, and log filters. RPC reads must use canonical persisted state.
- `internal/evm/p2p`: versioned EVM transaction relay and bounded block payload handling, reusing no untrusted native transaction shortcuts.
- `internal/evm/store`: crash-safe state snapshots and journal/replay support tied to canonical block hashes.

The exact interpreter dependency and storage/trie backend must be selected only after checking compatibility with Go 1.22, deterministic execution, licensing, dependency size, and the node's existing persistence model. Do not introduce an unpinned dependency.

## Transaction and account rules

- Recover secp256k1 signers from canonical signed EVM envelopes.
- Require the configured EVM chain ID; reject replay on other EVM networks.
- Validate nonce, intrinsic gas, gas limit, fee caps, sender affordability, and block gas limit before execution.
- Charge gas deterministically, refund unused gas according to the selected fork rules, and credit fees according to a separately specified consensus destination/burn rule.
- Apply value transfer and contract state changes in an isolated state snapshot. On revert, discard contract writes and logs while applying gas charges exactly as the selected fork requires.
- Reject malformed, oversized, or unsupported transaction types deterministically.
- Native Ed25519 UTXO transactions remain validated by the existing native path and cannot be reinterpreted as EVM transactions.

## BTC identity and contract address

- Native asset remains `btc:native` in the UTXO domain; native `btc...` addresses and Ed25519 ownership remain unchanged.
- If BTC is chosen as the EVM gas currency, its EVM account balance is an EVM-domain balance, not a native UTXO output.
- No ERC-20 contract address exists for the EVM native gas currency.
- An ERC-20 BTC representation may be deployed only after choosing a bridge/accounting model (lock-and-mint, consensus burn-and-mint, or clearly independent issuance), proving supply invariants, and verifying deployed bytecode on the canonical chain.
- Never display a fabricated contract address or equate an external Bitcoin reserve with spendable EVM balances without a verified conversion protocol.

## Required implementation sequence

1. Reconcile and pin the exact V31 source/build recipe; reproduce the current two-node gate from that source.
2. Complete native-chain persistence/restart and reorganization acceptance tests before adding another state machine.
3. Add pure EVM transaction decoding, signature recovery, chain-ID, nonce, and validation tests without changing block validity.
4. Add deterministic executor/state tests using pinned upstream EVM test vectors.
5. Add persisted state snapshots, atomic block application, rollback, and replay tests.
6. Add consensus roots and versioned block/header integration behind an unactivated protocol version.
7. Add P2P relay and two-node conformance tests proving identical block hashes, state roots, receipts, and logs.
8. Add read-only canonical JSON-RPC, then transaction submission to a private test harness only.
9. Conduct independent review and a coordinated hard-fork/activation plan. Production activation requires explicit operator approval.

## Acceptance gates

- Existing native UTXO, wallet, P2P, and block-validation tests pass unchanged.
- Identical signed EVM vectors yield identical sender, validity, gas, receipts, logs, and state roots on two independent nodes.
- Invalid chain IDs, signatures, nonces, gas limits, fee fields, and oversized payloads are rejected identically.
- Contract create/call, storage, logs, revert, out-of-gas, and precompile vectors pass for the pinned fork.
- Crash/restart/replay and chain reorganization restore byte-identical EVM state and receipt roots.
- RPC returns only canonical persisted data.
- No production balances, reserve, bridge credits, token minting, swaps, deposits, or withdrawals are changed or enabled by this work.

## Explicitly not delivered by this specification

This ADR does not implement an EVM interpreter, select the final chain ID, deploy a token contract, prove BTC reserve backing, create a Binance Web3 network entry, or authorize production activation. It is the implementation contract for subsequent code changes and review.
