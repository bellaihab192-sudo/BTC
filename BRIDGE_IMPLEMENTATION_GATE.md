# BTC Cross-Chain Bridge — Implementation Gate

**Current state: DESIGN / READ-ONLY ONLY. No bridge is deployed. No deposits or withdrawals are accepted.**

This document defines the first safe implementation milestone. It deliberately does not publish invented contract addresses, validator identities, RPC endpoints, custody keys, or reserve balances.

## 1. Scope and network identity

The local chain is `btc-mainnet-v10`, with native asset `btc:native` and address prefix `btc`. It is the project's own independent chain, not Bitcoin Core's Bitcoin Mainnet. A BTC-network address is not a Bitcoin Mainnet address.

A symbol such as BTC, ETH, USDT, USDC, BNB, SOL, or XRP is not a unique cross-chain asset identifier. Every external asset must be identified by its chain, network/genesis identity, and (where applicable) canonical token contract or mint.

## 2. External networks in the agreed rollout scope

The requested external targets are Ethereum (ETH, USDT, USDC), BNB Smart Chain (BNB, USDT, USDC), Solana (SOL), and XRP Ledger (XRP). USDT and USDC must be registered separately on each issuing chain; symbols alone are never identifiers. Bitcoin Mainnet observation is a separate read-only integration and does not establish a bridge for the project's native coin.

## 3. Bitcoin Mainnet observer (read-only; separate from native-coin bridging)

Bitcoin Mainnet is the first adapter to design because it is UTXO-based and is the closest external settlement model to this candidate chain. However, the current candidate transaction format has ordinary Ed25519 ownership signatures and no Bitcoin Script, HTLC, timelock, Taproot, or SPV-proof verifier. Therefore a trust-minimized BTC bridge cannot be enabled by simply adding an RPC URL.

Before any BTC transfer is enabled, choose and independently review one custody model:

- **Atomic swap / HTLC:** requires compatible hash-lock and time-lock spend conditions on both chains, safe refund paths, correct timeout ordering, and wallet support. These primitives are not currently present on the candidate chain.
- **Federated or threshold custody:** requires a published signer set, threshold policy, key ceremony, hardware-backed key custody, rotation/recovery procedures, withdrawal limits, independent monitoring, and a public audit. This is a trusted custody bridge, not trustless.
- **Bitcoin light-client verification:** requires consensus header validation, difficulty/work verification, reorg handling, and proof-of-inclusion verification in the candidate chain. A simple explorer API response is not proof.

No model is selected or active yet.

## 4. Adapter contract

Each chain adapter must implement the same lifecycle, but chain-specific verification remains separate:

1. `IdentifyNetwork`: verify immutable chain identity (Bitcoin genesis hash / EVM chain ID plus genesis identity / Solana genesis identity / XRPL network identity).
2. `ObserveDeposit`: discover a transaction from an independent node or verifier; never trust a client-supplied transaction hash alone.
3. `VerifyDeposit`: validate destination, asset, amount, confirmations/finality, inclusion proof or trusted quorum, and replay protection.
4. `RecordFinalizedDeposit`: persist a unique source-chain event ID and candidate-chain credit intent atomically.
5. `AuthorizeWithdrawal`: enforce signer threshold, policy limits, destination validation, and replay-safe nonce.
6. `BroadcastWithdrawal`: broadcast only after authorization; persist txid and monitor confirmation/reorg status.
7. `Reconcile`: continuously compare observed deposits, liabilities, signer-held funds, and outstanding withdrawals.

All amounts use integer base units. Floating-point amounts are prohibited. Each source event is unique by (network identity, transaction ID, event/output index). A reorg must be able to reverse an unfinalized observation without creating spendable candidate-chain credit.

## 5. Minimum operational controls

- Separate read-only observer credentials from signing credentials.
- Keep private keys outside GitHub, source archives, logs, and chat; use a dedicated HSM/MPC or audited custody system.
- Require independent observers and a documented threshold before signing.
- Use per-chain confirmation/finality policies and explicit reorg states.
- Enforce global and per-asset deposit/withdrawal caps, rate limits, pause switch, and emergency signer rotation.
- Publish proof-of-reserves and proof-of-liabilities methodology; a wallet balance alone is not proof of solvency.
- Run adversarial tests for duplicate events, replay, partial failure, chain reorgs, RPC disagreement, signer outage, and database recovery.
- Complete independent security review before accepting any public funds.

## 6. Network registry status

| Network | Adapter status | Deposits | Withdrawals | Required next work |
|---|---|---:|---:|---|
| Ethereum | Not implemented | Disabled | Disabled | Verify chain ID and genesis identity; deploy audited lock/mint/burn contracts; independent event finality and signer policy |
| BNB Chain | Not implemented | Disabled | Disabled | Verify chain ID and genesis identity; deploy audited lock/mint/burn contracts; independent event finality and signer policy |
| Solana | Not implemented | Disabled | Disabled | Verify genesis identity; deploy audited program; finalized transaction verifier and signer policy |
| XRP Ledger | Not implemented | Disabled | Disabled | Verify network identity; establish validated-ledger proof policy and destination-tag handling |
| BTC Mainnet observer | Read-only observer only | Disabled | Disabled | Observer cannot credit the local chain; select separate custody/verification model before any bridge |
| Ethereum | Not implemented | Disabled | Disabled | Chain identity, contract, event verifier, finality policy, signer model |
| BNB Chain | Not implemented | Disabled | Disabled | Chain identity, contract, event verifier, finality policy, signer model |
| Solana | Not implemented | Disabled | Disabled | Genesis identity, program, finalized transaction verifier, signer model |
| XRP Ledger | Not implemented | Disabled | Disabled | Network identity, validated-ledger proof policy, destination-tag handling |
| USDT / USDC | Not implemented | Disabled | Disabled | Separate adapter per issuing network and canonical token contract/mint |

## 7. Release gates

- [ ] Freeze the candidate-chain bridge-credit transaction semantics and replay protection.
- [ ] Select and document a custody/verification model independently for each target chain.
- [ ] Implement Bitcoin read-only observer against an independently operated Bitcoin node.
- [ ] Verify transaction inclusion and confirmation depth; simulate reorgs.
- [ ] Implement a durable event journal with idempotent processing.
- [ ] Complete testnet-only end-to-end tests with valueless test assets.
- [ ] Audit the candidate-chain credit/withdrawal state machine.
- [ ] Publish signer identities/policy and reserve addresses only after the custody model is chosen.
- [ ] Independently audit, run a monitored test period, and obtain explicit launch approval.
- [ ] Enable deposits first with strict caps; enable withdrawals only after reconciliation and recovery drills.

**Hard rule:** until every gate for a specific network is complete, its API and UI must report `not_implemented` / `disabled`. Do not return a successful quote, deposit address, withdrawal broadcast result, or claim of live liquidity for that network.
