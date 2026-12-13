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

**Implementation decision:** use a federated threshold-custody model as the initial bridge architecture for BTC Mainnet v10. This is a trusted custody bridge, not a trustless bridge. The signer threshold, signer identities, key ceremony, hardware custody, rotation/recovery procedures, and per-asset limits must be independently approved and published before any deposit or withdrawal can be enabled.

**Operational status:** architecture selected. A separate read-only Bitcoin observer implementation is committed under `bridge-observer/` with a dedicated Dockerfile, configuration guide, Bitcoin Mainnet genesis checks, active-chain and inclusion-proof checks, exact scriptPubKey allowlisting, integer-satoshi conversion, and authenticated observation endpoints. Its append-only JSONL journal records verified txid/vout observations, deduplicates unchanged state transitions, fsyncs writes, exposes a read-only events endpoint, and records reorg state. Five journal regression tests (restart replay, idempotency, confirmation updates, corrupt-log fail-closed behavior, and reorg persistence) passed in GitHub Actions. The Dockerfile permission ordering was corrected, and CI now runs race-enabled tests and builds the Docker image. The observer CI run (`49064070762`, commit `bab63892565b467c86b357902404d5f26e28ea6b`) passed: Go formatting, race-enabled tests, `go vet`, binary build, and Docker image build. The GROSS CHAIN journal hardening and replay-conflict tests were added in commits `3b4baf8` and `33ec40e`; an isolated Go module and CI job were added in `0862a83` and `dbca122`. The combined CI run `49064283032` completed successfully, including observer race tests, journal race tests, `go vet` for both packages, and the observer Docker image build. The new journal rejects same-event-ID payload conflicts and syncs its data and parent directory before reporting a durable write. This journal remains a separate root-repository package; it has not yet been integrated into the archived production node source or deployed. This verifies the image build only; it does not deploy the observer or configure live RPC. The Railway observer service still has no configuration in the Mainnet environment, and no independent Bitcoin Core RPC credentials or approved custody script set have been provisioned. No observer is deployed; no bridge-credit consensus rule, signer quorum, custody service, or withdrawal executor is deployed. Therefore every external deposit and withdrawal remains disabled.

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

## 6. Network and asset registry status

Network identity and asset identity are separate records. The network registry contains one row per chain; the asset registry contains one row per native or token asset. An asset is not bridgeable until its canonical identifier and verifier are configured and independently checked.

| Network | Chain identity | Adapter | Deposits | Withdrawals |
|---|---|---|---:|---:|
| BTC Mainnet observer | Bitcoin genesis hash | Read-only observer only | Disabled | Disabled |
| Ethereum | EVM chain ID + genesis hash | Not implemented | Disabled | Disabled |
| BNB Smart Chain | EVM chain ID + genesis hash | Not implemented | Disabled | Disabled |
| Solana | Genesis identity | Not implemented | Disabled | Disabled |
| XRP Ledger | Network / validated-ledger identity | Not implemented | Disabled | Disabled |
| Local BTC chain | `btc-mainnet-v10` | Native consensus | Native transfers only | Native transfers only |

| Asset key | Network | Canonical asset identifier | Status |
|---|---|---|---|
| `btc:native` | Local BTC chain | `btc:native` | Native asset |
| `ethereum:native:ETH` | Ethereum | Native asset | Observe/configure only; disabled |
| `ethereum:erc20:USDT` | Ethereum | Contract address required | Unconfigured; disabled |
| `ethereum:erc20:USDC` | Ethereum | Contract address required | Unconfigured; disabled |
| `bsc:native:BNB` | BNB Smart Chain | Native asset | Observe/configure only; disabled |
| `bsc:erc20:USDT` | BNB Smart Chain | Contract address required | Unconfigured; disabled |
| `bsc:erc20:USDC` | BNB Smart Chain | Contract address required | Unconfigured; disabled |
| `solana:native:SOL` | Solana | Native asset | Observe/configure only; disabled |
| `solana:spl:USDT` | Solana | Mint address required | Unconfigured; disabled |
| `solana:spl:USDC` | Solana | Mint address required | Unconfigured; disabled |
| `xrpl:native:XRP` | XRP Ledger | Native asset | Observe/configure only; disabled |

Do not treat the asset keys above as verified contract or mint addresses. Canonical identifiers must be populated from authoritative issuer/network sources and checked against the configured network identity before any adapter can accept events.

## 7. GROSS CHAIN event journal contract

GROSS CHAIN must index observed market and bridge events without granting the indexer authority to mint, burn, unlock, or credit assets. The journal is an append-only evidence record; execution and accounting are separate services.

Every normalized event must carry:
- `event_id`: deterministic idempotency key derived from immutable network identity, transaction ID, and event/output index (or ledger sequence/index where applicable).
- `network_id` and `network_genesis`: chain identity verified by the adapter, never a user-supplied label alone.
- `asset_key`: chain-qualified asset registry key; token contract/mint is mandatory for non-native assets.
- `tx_id`, `event_index`, `block_or_ledger_id`, and `block_height_or_ledger_index`.
- `from`, `to`, `amount_base_units` as an integer string, and `decimals` from the verified asset registry.
- `observed_at`, `confirmations_or_finality`, and `verification_source`.
- `state`: `observed`, `confirming`, `finalized`, `reorged`, `rejected`, or `manual_review`.
- `journal_version` and a content hash so records can be audited.

Journal invariants:
1. A unique constraint on `event_id` makes ingestion idempotent; replaying the same event must not create a second credit intent.
2. State transitions are monotonic except that a chain reorganization may move a non-final event to `reorged`; a finalized event is never silently rewritten.
3. A reorged, rejected, or unfinalized event cannot create a spendable local-chain balance.
4. A finalized observation creates at most one separate credit-intent record. That intent remains non-executable until the bridge verifier and custody policy authorize it.
5. Market observations (price, pool reserves, volume, liquidity) are stored separately from bridge deposits and liabilities. Quotes must identify source, timestamp, asset identity, and confidence; stale or missing observations are not displayed as live liquidity.
6. Reconciliation compares finalized deposits, minted/credited liabilities, signer-held or contract-held reserves, withdrawals, and pending intents per asset. Any mismatch pauses that asset route.

This contract is an indexing and audit boundary only. It does not itself implement an adapter, prove external finality, or enable bridge transfers.

## 8. Release gates

- [ ] Freeze the candidate-chain bridge-credit transaction semantics and replay protection.
- [ ] Select and document a custody/verification model independently for each target chain.
- [x] Implement an isolated read-only Bitcoin observer service (source committed; Go checks and Docker image build passed in CI).\n- [ ] Configure and deploy it against an independently operated Bitcoin Mainnet full node with a persistent volume mounted at `/data`.
- [ ] Verify transaction inclusion and confirmation depth; simulate reorgs.
- [ ] Integrate observer events into the durable, idempotent GROSS CHAIN accounting journal defined above; the Bitcoin observer journal alone does not implement candidate-chain credits.
- [ ] Complete testnet-only end-to-end tests with valueless test assets.
- [ ] Audit the candidate-chain credit/withdrawal state machine.
- [ ] Publish signer identities/policy and reserve addresses only after the custody model is chosen.
- [ ] Independently audit, run a monitored test period, and obtain explicit launch approval.
- [ ] Enable deposits first with strict caps; enable withdrawals only after reconciliation and recovery drills.

**Hard rule:** until every gate for a specific network is complete, its API and UI must report `not_implemented` / `disabled`. Do not return a successful quote, deposit address, withdrawal broadcast result, or claim of live liquidity for that network.


## 9. EVM observer and account-credit safety boundary (追加)

The isolated Ethereum/BNB observer branch is an observation prototype only. Its single configured `EVM_DEPOSIT_ADDRESS` is a shared destination, not a per-user deposit identity. A transfer to that address cannot identify which local BTC account owns the funds. **No account balance may be credited from this shared address**, even if the transaction, token log, and confirmation count are valid.

Before EVM deposits can be credited:
- Provision a unique deposit address per account and per EVM network, or use a rigorously verified contract-wallet/memo scheme with an unambiguous account mapping.
- Prove control of each external EVM deposit address using an EVM-compatible signature verification flow (for example, chain-aware EIP-712/EIP-191 verification with replay protection). The local BTC-chain Ed25519 address-binding proof does not prove control of an Ethereum/BNB address.
- Bind each observation to the actual source chain identity and canonical asset contract. Do not treat a chain name, token symbol, or caller-provided `VerificationSource` string as cryptographic evidence.
- Verify source finality using an independently trusted verifier policy; a configured confirmation count is a policy threshold, not consensus finality.
- Only then may a separate authenticated settlement service submit a verified credit intent to the local BTC chain, with idempotency and reconciliation.

The current `depositledger.FinalizedEvent` API is a testable accounting primitive, not a production trust boundary: its exported Go struct can be constructed by any in-process caller, and its `VerificationSource` field is only text. It must not be wired to an HTTP handler or public observer endpoint as-is. In addition, the current ledger identity fields describe the local BTC ledger, while EVM observations describe Ethereum or BNB; those source identities must be represented separately rather than compared as if they were the same chain.

**Current operational result:** EVM observer = read-only; shared deposit address = attribution impossible; local deposit ledger = isolated primitive; EVM-to-BTC credits = disabled; withdrawals = disabled; swaps/AMM execution = disabled.


## Signed deposit attestation gate (development-only)

The isolated `depositledger` primitive now rejects unsigned caller-supplied
"finalized" events. A caller must open it with an explicitly configured
Ed25519 verifier public key and submit an attestation over the canonical
serialized event. The signed event binds the local BTC ledger identity and the
external source-chain ID/genesis identity separately, as well as the asset,
transaction, block, recipient, amount, and finality fields.

This is only a cryptographic caller-authentication boundary. It does **not**
prove that an attestor correctly verified an external chain, does not implement
Ethereum/BNB proof verification, does not establish customer ownership of the
shared EVM deposit address, and does not create spendable native-chain UTXOs.
No verifier private key, signer service, API integration, or production
attestation policy is deployed. Do not configure a production key or enable
credits from this prototype. A production verifier requires independently
audited source-chain canonicality/finality checks, key isolation and rotation,
unique customer deposit attribution, reconciliation, and a transactional
consensus-integrated credit/withdrawal design.


## 10. EVM account ownership registry prototype (development-only)

An isolated `evmaddressbinding` package now defines network-scoped account/address
bindings. Challenges include the authenticated local account ID, EVM chain ID,
verified genesis hash, target address, one-time nonce, and expiry. Failed
verification consumes the nonce, and persisted bindings are scoped to the
(chain ID, genesis hash, address) tuple.

**Critical limitation:** the package requires an injected
`PersonalSignVerifier`; this repository does not yet provide the concrete,
audited secp256k1/EIP-191 signature recovery implementation. Its unit tests use
a fake verifier and prove registry behavior only, not cryptographic EVM
signature correctness. It is not wired to authentication, the EVM observer,
deposit ledger, website, or Mainnet. Do not accept user signatures or credit
deposits using a mock or unreviewed verifier. Production use requires a
well-reviewed EIP-191/EIP-712 implementation, strict signature malleability
and v/r/s validation, chain/genesis-bound domain separation, authenticated
account middleware, unique per-account/per-chain deposit destinations, and
independent security review.
