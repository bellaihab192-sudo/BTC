# BTC Network deployment status

**Status: local development bundle only — NOT a public mainnet deployment.**

**Canonical source:** V31 integration on the V10 Genesis candidate. Network ID is
`btc-mainnet-v10`; the manifest Genesis hash is
`bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31`.
The 5,000,000 BTC reserve is committed to candidate Genesis consensus and counts
toward the 21,000,000 BTC hard cap. These parameters remain a not-launched candidate;
this source migration and CI validation do not constitute a genesis ceremony or launch.

This package contains a Go node prototype, a read-only swap preview, native-BTC
reserve accounting, and a localhost-only Docker Compose profile. It does not
contain a production consensus implementation or a deployable cross-chain DEX.

## Run locally

Requirements: Docker Engine with the Compose plugin.

```sh
docker compose -f compose.devnet.yml up --build -d
curl http://127.0.0.1:8081/health
curl http://127.0.0.1:8081/api/v1/network/identity
curl http://127.0.0.1:8081/api/v1/liquidity/reserves
```

Open `http://127.0.0.1:8081/swap` on the same machine. The host ports are bound
to loopback; this profile is not intended to be exposed to the internet.

Stop with `docker compose -f compose.devnet.yml down`. Persistent chain data is
kept in the named `btc-data` volume. Back it up before experimenting.

## Mainnet launch blockers

Do not launch a public mainnet or accept deposits until all items below are complete:

- [ ] Deterministic consensus specification and independent implementation review.
- [ ] Difficulty retargeting, timestamp rules, coinbase maturity, fee policy.
- [ ] Deterministic fork choice and tested chain reorganization handling.
- [ ] Production P2P protocol: peer authentication/rate limits, bounded messages,
      DoS controls, peer scoring, synchronization validation.
- [ ] RPC authentication/authorization, request limits, safe bind defaults,
      transaction policy, and operational separation from public APIs.
- [ ] Durable crash-safe storage, migration rules, backups and restore drills.
- [ ] Wallet seed backup/recovery and key-management review.
- [ ] Consensus, cryptography, networking and wallet audits; public testnet period.
- [ ] Reproducible genesis ceremony and published network parameters.
- [ ] Independent monitoring, alerting, incident response and upgrade governance.
- [ ] Consensus-enforced swap execution and asset-aware accounting, or a separately
      audited bridge/atomic-swap design for each external chain.
- [ ] Funded, independently verifiable reserves and insolvency/reorg/pause testing.

## Liquidity truthfulness

The reserve endpoint reports only native BTC UTXOs tagged by the chain's current
reserve mechanism. It is not a two-sided AMM pool, does not provide swap execution,
and does not prove any ETH/USDT/USDC/BNB/SOL/XRP backing. The swap page keeps
unsupported markets disabled and quotes unavailable. Never label this preview as
live liquidity, an exchange, or a deployed mainnet.

## Latest wallet/node iteration

- [x] Experimental signed-transaction relay to explicitly connected P2P peers.
- [x] Independent receiver-side transaction and pending-input validation.
- [x] Read-only local mempool endpoint (`GET /mempool`).
- [ ] Production gossip, peer authentication, rate limiting, durable mempool,
      chain-reorg reconciliation, and public network security review remain open.

## BTC V6 iteration

- [x] Peer chain candidate rebuilt from configured genesis and all blocks revalidated.
- [x] Reject incompatible peer difficulty/genesis.
- [x] Deterministic longer-chain selection for this fixed-difficulty prototype.
- [x] Reorganization callback exposes detached and attached transactions.
- [x] Local mempool reconciliation after an adopted branch.
- [ ] Cumulative-work fork choice and difficulty retargeting.
- [ ] Chain/mempool concurrency model and production-grade P2P security.


## BTC V7 iteration

- [x] Bounded difficulty retargeting and compounding at configured intervals.
- [x] Median-past-time check against up to eleven prior blocks.
- [x] Per-block work and cumulative-work fork choice.
- [ ] Freeze consensus parameters, add future-drift checks, and run adversarial simulations.
- [ ] Independent consensus/security audit and public testnet soak period.


## BTC V8 iteration

- Added coinbase-height commitment to make each block reward transaction unique, even when the same payout address is used repeatedly.
- Enforced 100-block coinbase maturity in block and mempool validation.
- Added spendable-balance reporting and wallet-side immature-coinbase filtering.
- Bumped candidate network ID and genesis hash because this is a consensus-breaking candidate reset.
- Still not deployed; prior candidate databases are incompatible and must not be mixed.


## BTC V9 — address-bound native reserve ownership (development milestone)

- [x] A liquidity deposit must preserve the input owner's address on all outputs.
- [x] Liquidity operations reject mixed-owner inputs.
- [x] A reserve withdrawal must return outputs to the reserve owner's address.
- [x] Added deterministic `/api/v1/liquidity/owners?pool_id=...` index derived from canonical live UTXOs.
- [x] Added consensus-transition tests for redirected deposits/withdrawals and mixed owners.
- [ ] Transferable LP shares, proportional partial withdrawals, fee accounting and swap execution are not implemented. Address-bound ownership is not an LP token.
- [ ] Reorg, adversarial and external consensus review; this remains a local development candidate.

## BTC V10 — proportional reserve position view

- [x] Added deterministic address-level proportional reserve position calculation.
- [x] Added `GET /api/v1/liquidity/positions?pool_id=...` with chain height/tip binding.
- [x] Uses arbitrary-precision intermediate arithmetic and floor rounding at 8 decimals.
- [x] Added tests for proportional ownership and empty pools.
- [ ] This is a read-only, non-transferable accounting view—not LP tokens, fee rights, an AMM, or swap execution.
- [ ] Mainnet launch blockers above remain open; do not accept real funds.

## V11 status — multi-asset UTXO foundation

Implemented per-asset UTXO conservation, optional output asset identifiers,
asset-filtered wallet construction, and an address asset-balance endpoint.
Non-native issuance and external asset verification are not implemented.
This remains a development candidate and is not safe to expose as a public
mainnet or exchange backend.

## V12 status — read-only AMM quote mathematics

- [x] Added deterministic constant-product exact-input quote calculations with basis-point fees.
- [x] Added minimum-output calculation for caller-specified slippage bounds.
- [x] Used arbitrary-precision intermediate arithmetic and validation tests.
- [x] Corrected BTC market/holder metrics to exclude non-native asset units.
- [ ] Quote engine is not connected to canonical on-chain pool reserves and always marks execution unavailable.
- [ ] Two-asset consensus pools, swap settlement, LP tokens, bridge verification and real external liquidity remain unimplemented.

## V13 AMM engine boundary

V13 includes an in-memory AMM state-machine prototype for development tests
only. It is not consensus-integrated, not persisted, and does not represent
live swaps, external bridge support, or funded on-chain markets. Mainnet remains
not deployed and requires protocol integration, audits, and operational review.

## V14 — checksummed AMM development snapshots

- [x] Versioned local snapshot format with deterministic pool ordering.
- [x] SHA-256 integrity checksum and strict pool/LP accounting validation.
- [x] Atomic file replacement and restrictive file permissions.
- [x] Read-only `GET /api/v1/amm/state` endpoint with non-consensus status flags.
- [ ] Snapshot is not canonical chain state, not reorg-aware, and not proof of reserves.
- [ ] Signed AMM transaction encoding, consensus pool transitions, LP mint/burn,
      fee accounting, replay/reorg validation and security audit remain mandatory.

## V15 — consensus-derived AMM pool registry

- [x] Added signed `pool_create` transaction metadata with canonical asset order and bounded fee policy.
- [x] Pool registration is applied only during canonical block acceptance and committed by transaction/block hashes.
- [x] Duplicate pool IDs are rejected across canonical history and within a single block.
- [x] Chain loading rebuilds the registry by replaying blocks; local AMM snapshots cannot create registrations.
- [x] Added read-only `GET /api/v1/amm/pools` with block height/tip metadata.
- [ ] This is registry metadata only: no two-sided reserves, LP tokens, swaps, fee distribution, or verified external assets.
- [ ] Mainnet launch blockers and independent consensus/security audits remain open.

## V16 — consensus-locked AMM reserve UTXOs

- [x] Added signed `pool_fund` action for registered pairs, requiring both assets and one owner.
- [x] Reserve UTXOs carry a pool tag committed by the signed transaction and block hash.
- [x] Ordinary transactions cannot spend tagged AMM reserve UTXOs.
- [x] Added `pool_close` full-exit transition returning exact reserves to the sole reserve owner.
- [x] Added canonical UTXO-derived `GET /api/v1/amm/reserves` view with chain tip metadata.
- [x] Added consensus transition and block-acceptance tests for funding and ordinary-spend rejection.
- [ ] No LP tokens, partial deposits/withdrawals, swaps, fee distribution, external asset verification or bridge backing.
- [ ] Reorg/fork adversarial test campaign, independent consensus audit, and public testnet soak remain launch blockers.


## V17 — consensus-validated AMM swaps

- [x] Added signed `pool_swap` consensus action for registered/funded pools.
- [x] Swaps consume all current pool reserve UTXOs and recreate updated reserves.
- [x] Enforced single trader ownership, reserve-owner authorization, exact asset reconciliation, and per-asset conservation.
- [x] Enforced fee-aware integer constant-product exact-input output with arbitrary-precision intermediate arithmetic.
- [x] Added transition tests and block-acceptance test proving canonical UTXO reserves update.
- [ ] LP tokens, partial deposits/withdrawals, fee distribution, user-facing swap submission, bridge verification, external liquidity, and independent security audit remain unimplemented.
- [ ] Public mainnet deployment remains blocked by the checklist above.

## V18 — deterministic canonical replay and higher-work candidate validation

- [x] Added `ReplayCanonical` to rebuild UTXOs, issued supply, AMM registry and reserve state by validating every block from the configured genesis.
- [x] Added `ReplaceCanonical` candidate evaluation; it returns a rebuilt candidate only when cumulative work is strictly greater than the current chain.
- [x] Failed candidate replay leaves the active chain object untouched.
- [x] Added tests for replay determinism, invalid candidate rejection, wrong genesis rejection, and equal-work replacement rejection.
- [ ] This is a consensus replay primitive, not a complete peer fork manager: branch discovery, chain/mempool atomic swap, detached-transaction re-admission, persistence rollback, concurrency locking and crash recovery remain to be implemented and tested.
- [ ] V17 swap accounting remains single-owner reserve based. LP tokens, proportional deposits/withdrawals, fee distribution, user-facing signed swap submission and external-chain bridge verification remain unimplemented.
- [ ] This bundle is still a local development candidate. Do not expose it as mainnet or accept public deposits; all launch blockers above remain open.


## V28 final deployment gate review

The repository now contains V28 reserve/LP/fee audit views and accounting tests.
These are useful development controls, but they do not remove the mainnet blockers.
In particular:

- The P2P service is a prototype TCP snapshot/transaction relay, not a hardened
  public peer protocol. It must not be exposed to arbitrary internet peers.
- The HTTP server exposes state-changing routes (including transaction submission
  and mining) without authentication. It must remain private; do not publish the
  RPC listener or place it behind a public reverse proxy.
- The configured genesis is still explicitly a candidate with a synthetic epoch
  timestamp. A public launch requires a reviewed, reproducible genesis ceremony
  and frozen consensus parameters.
- V28 reserve auditing is not threshold/multisig custody and does not establish
  third-party custody or external-chain backing.
- The swap UI is a preview. There are no verified external-chain adapters or
  funded external-asset pools, so cross-chain swap routes remain unavailable.
- No cloud host, DNS zone, TLS certificate, monitoring account, or operator
  credentials are part of this source bundle. No external deployment was performed.

**Safe next milestone:** a closed, operator-controlled testnet after the P2P and RPC
security work is completed. A public mainnet or public-value testnet is not approved
by this release review. Do not accept deposits, advertise a live exchange, or promise
real liquidity based on this bundle.


## V31 source-of-truth correction — 2026-12-31

This section supersedes stale release labels above where they conflict with the
current `main` source and merged PRs #117 and #118.

- The canonical V31 Genesis hash pinned in `node/cmd/node/main.go` and the
  deterministic consensus test is
  `bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31`.
- The stable consensus network identifier remains `btc-mainnet-v10`. V31 is
  the software/release identity; do not rename the chain ID as a cosmetic fix.
- The native reserve signer readiness endpoint reports only whether the configured
  seed derives the configured reserve address. It does not sign, broadcast, or
  prove a funded spendable reserve.
- The canonical AMM transition validator supports native pool transitions in
  consensus, but the user-facing remote-signer submission change in PR #106 is
  still a draft and has no durable reservation/idempotency lifecycle.
- The Geth/EVM package is not yet wired through node startup, canonical block
  application, P2P reorganization, paired-state recovery, and authenticated
  Ethereum JSON-RPC. Keep EVM activation disabled until that integration is tested.
- The pinned identity and peer-readiness gate do not prove that a production
  network has been deployed. Railway inspection on 2026-12-31 found the existing
  `btc-node` service still configured with `blockstream/bitcoind:latest`;
  a proposed source/mount change was staged but not deployed. Preserve that
  Bitcoin Core service and its data volume; deploy V31 separately with its own
  persistent storage after configuration review.
- Do not accept public deposits, enable withdrawals, or advertise live exchange
  liquidity until production P2P/RPC security, durable storage/recovery, independent
  consensus review, two-node convergence/reorg tests, reserve custody proof,
  and end-to-end settlement tests pass.

The genesis identity pin is a source-level milestone, not a declaration that
public Mainnet operations, EVM, withdrawals, or swaps are live.
