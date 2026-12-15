# Bitcoin Core v3 — interoperability development baseline

This repository is a continuation of the supplied Go UTXO/PoW prototype. It is an
educational development baseline, **not production software, not Bitcoin Core, and
not yet a live exchange or cross-chain liquidity network**.

## Existing functionality
- UTXO transactions with Ed25519 signatures.
- Double-SHA-256 transaction and block identifiers / proof of work.
- 21,000,000-unit supply cap and 210,000-block halving schedule.
- Basic wallet key generation and JSON chain persistence.
- Basic TCP peer snapshot exchange and HTTP node endpoints.

## Important limitations
The supplied v2 code uses a fixed difficulty and does not yet implement a production
mempool, dynamic difficulty retargeting, robust fork choice/reorganizations, coinbase
maturity, script execution, consensus-enforced DEX pools, bridge verification, HTLC
scripts, or centralized exchange connectivity. The P2P snapshot protocol and RPC
server are development-only and are not safe for public mainnet use.

## Cross-chain liquidity goal
The intended architecture and rollout gates are documented in
[`docs/INTEROPERABILITY.md`](docs/INTEROPERABILITY.md). The native coin is a real
asset only on this chain once its consensus network is deployed and operating.
External trading requires actual funded reserves or order books. Cross-chain access
requires chain-specific verification/bridge or atomic-swap implementations. Exchange
listings require independent approval. Software cannot guarantee trading against
all currencies on all networks by itself.

## Build and test
Requires Go 1.22+.

```sh
go test ./...
go run ./cmd/node -data ./data -listen 127.0.0.1:8338 -rpc 127.0.0.1:8081
```

Create a development wallet:

```sh
go run ./cmd/node -new-wallet ./wallet.json
```

Connect a second local development node:

```sh
go run ./cmd/node -data ./data2 -listen 127.0.0.1:8339 -rpc 127.0.0.1:8082 -peer 127.0.0.1:8338
```

## Safety
Do not expose the development RPC/P2P ports to the public internet or use real funds.
Do not advertise live liquidity, exchange availability, or cross-chain backing until
those systems are implemented, independently audited, deployed, and funded.

## Native DEX status

See `docs/NATIVE_DEX_SPEC.md`. The current chain stores only the native BTC asset in its UTXO model. Consequently a real multi-asset DEX cannot safely be enabled yet: asset-aware UTXOs and per-asset conservation are a consensus prerequisite. Market APIs intentionally report no pools and no verified price until actual on-chain pools and trades exist. This avoids fabricated liquidity or prices.


### Native BTC liquidity reserves (development milestone)

Native BTC can now be designated as an on-chain liquidity reserve using signed `add`/`remove` transaction actions. Tagged reserve UTXOs are consensus-validated, cannot be spent by ordinary transactions, and are re-derived from the canonical chain on reload. Read totals at `GET /api/v1/liquidity/reserves`, pool details at `GET /api/v1/liquidity/pool?id=...`, and backing outpoints at `GET /api/v1/liquidity/utxos?pool_id=...`. Reserve ownership is address-bound: consensus rejects deposits whose reserve outputs change the input owner's address, mixed-owner liquidity operations, and withdrawals redirected to another address. `GET /api/v1/liquidity/owners?pool_id=...` provides a deterministic owner/reserve/UTXO index derived from canonical live UTXOs. This is not yet a transferable LP-share token, does not distribute swap fees, and does not enable swaps. Submit a signed transaction to `POST /tx`, then mine pending transactions with `POST /mine?address=btc...`. This is real native-coin reserve accounting; it is not yet a swap-enabled DEX and does not fabricate a USD price.

## Official BTC asset identity (mainnet candidate)

The native asset ticker is **BTC** (not BTC2). The protocol constants are:

- Network ID: `btc-mainnet-candidate-v9`
- Native asset ID: `btc:native`
- Address prefix: `btc`
- Precision: 8 decimal places
- Maximum supply: 21,000,000 BTC
- Initial block subsidy: 38.09532887 BTC; halving interval: 210,000 blocks
- Genesis hash candidate: `1285337d835c0e6d2d5de605014f10d447e3e5e15ab75f58c56f263d41d74476`

The network ID is committed into each block header payload and checked during block acceptance. This deliberately makes the BTC identity change a new incompatible chain: old `btc2` development wallets and chain data are not mainnet-compatible. The machine-readable candidate manifest is `network/mainnet-candidate.json`; the RPC identity endpoint is `GET /api/v1/network/identity`.

**Launch gate:** this is a mainnet identity candidate, not a deployed mainnet. Do not accept real funds or publish a claim of live DEX liquidity yet. The current implementation still needs production-grade difficulty retargeting, coinbase maturity, deterministic fork choice/reorganization, hardened P2P and RPC, wallet backup/recovery, operational monitoring, and independent consensus/security audits. Native BTC liquidity is only the sum of confirmed unspent reserve-tagged BTC UTXOs; it becomes nonzero only after users fund it on the running chain.

## Website swap interface (preview)

The node now serves an Arabic RTL swap page at `GET /swap` and exposes:

- `GET /api/v1/swap/assets` — native BTC plus a catalog of common external assets and their current support status.
- `GET /api/v1/swap/quote?from=BTC&to=ETH` — quote endpoint. It returns HTTP 503 until a verified adapter and a genuinely funded market exist for that pair.

The page intentionally disables unsupported assets and does not accept swap submissions. The current consensus model has only native BTC UTXOs; it has no Ethereum/BNB/Solana/XRP light-client verification, no external-asset accounting, and no funded BTC/quote-asset AMM pools. A website selector is not a bridge or a liquidity pool. To activate each pair safely, implement and audit that chain's proof verification, mint/burn or atomic-swap flow, replay protection, emergency controls, and real pool funding first.

## Local container bundle (development only)

A localhost-only Compose profile and deployment status checklist are included:
`compose.devnet.yml`, `Dockerfile`, and `ops/DEPLOYMENT_STATUS.md`.
Run `docker compose -f compose.devnet.yml up --build -d` and query
`http://127.0.0.1:8081/health`. The ports are loopback-bound. This does not deploy
public mainnet, create external liquidity, or enable cross-chain swaps.

Run `./scripts/verify-release.sh` for Go tests, vet, and build checks.


## Official BTC Wallet (experimental)

The node serves `/wallet`, a browser-side non-custodial wallet prototype. Ed25519 keys are generated in the browser; the private seed is exported only into a password-encrypted backup (PBKDF2-HMAC-SHA256, 310,000 iterations; AES-256-GCM). The node does not receive private keys. The wallet reads confirmed node UTXOs through `GET /api/v1/wallet/balance?address=...`. It now builds Ed25519-signed transactions in the browser and submits signed JSON to `POST /tx`; the node verifies signatures/UTXOs and rejects duplicate pending spends in its local mempool. The swap page links to the wallet.

**Current limitations:** accepted transactions are only in this node instance’s in-memory mempool; this prototype does not yet gossip pending transactions to peers, persist the mempool, provide confirmation tracking/history, or guarantee a production fee market. The chain is not a deployed public mainnet and has not passed an independent security audit. Cross-chain signing and swaps remain disabled. Do not use this experimental wallet to store significant funds. Use HTTPS in deployment; browser cryptography requires a secure context (localhost is permitted for development). Keep encrypted backups offline and never share the password or private key.


## Official visual identity
The wallet and swap pages display the Bitcoin logo supplied by the project owner from `https://cryptologos.cc/logos/bitcoin-btc-logo.png` as the header mark and favicon. The image is currently loaded remotely; an internet connection and the source host are required for the logo to appear. For production, confirm the image licence/permission and preferably vendor an approved copy locally.

## Transaction relay status (experimental)

The node now relays locally accepted signed transactions to its configured,
known P2P peers using a `transaction` message. Each receiving node independently
checks the transaction against its current UTXO set and its own pending-input
reservations before admitting it to its in-memory mempool. `GET /mempool` exposes
that node's current pending set. `POST /tx` reports acceptance and relay attempt;
it does not mean the transaction has reached every peer or been confirmed.

This is an experimental direct-peer relay, not production gossip. It has no
peer authentication, encrypted transport, durable mempool, peer discovery,
anti-spam fee policy, bounded per-peer quotas, or robust reorg reconciliation.
Do not expose the P2P or RPC listeners to the public internet or treat a mempool
entry as a confirmed payment.

### Wallet V4 history API

- `GET /api/v1/wallet/history?address=btc...` returns confirmed and local-pending wallet activity, including confirmation counts.
- `GET /api/v1/tx?txid=...` returns a confirmed transaction or a pending transaction known to this node.

These endpoints are node-local views. They are not SPV proofs, and pending entries are not final confirmations.

### Persistent transaction pool (experimental)

The node writes accepted pending transactions to `data/mempool.json` using an
atomic temporary-file rename and restrictive file permissions. On restart,
every saved transaction is revalidated against the rebuilt chain and pending
input conflicts are rejected before the transaction is restored. Transactions
included in a mined block are removed from the persisted pool. This is local
node persistence, not a network-wide mempool consensus guarantee; operators
must still monitor stale entries after chain reorganizations.

`GET /api/v1/node/mempool` reports the local pool size and persistence mode.

## BTC V7 — experimental difficulty retargeting and chainwork

The prototype now recalculates its leading-zero-bit proof-of-work target at
10-block boundaries after an initial warm-up period. Each retarget uses the
previous ten timestamps, clamps elapsed time to a 4x window, limits each
adjustment to two bits, and compounds from the previous difficulty. Blocks
must also have timestamps greater than the median of up to the previous eleven
blocks. Fork choice compares accumulated per-block work rather than height,
with a deterministic tip-hash tie-break for equal-work branches.

These rules are experimental and are not Bitcoin Core consensus-compatible.
They require a frozen public consensus specification, timestamp future-drift
rules, extensive adversarial simulations, chain-parameter review, upgrade
coordination, and independent security audits before any public mainnet launch.


## BTC V8 — coinbase maturity and issuance identity

- Coinbase transactions commit their block height, preventing repeated identical coinbase transaction IDs and UTXO overwrites when a miner reuses the same payout address.
- Coinbase outputs require 100 blocks of maturity before they can be spent. Wallet balance responses distinguish total confirmed UTXOs from spendable balance, and the browser wallet excludes immature coinbase outputs when selecting inputs.
- The consensus/network identifier and genesis hash changed for this candidate reset. V8 is intentionally incompatible with earlier candidate data; do not mix V7 and V8 databases or peers.
- The network remains an undeployed candidate, not a public mainnet.

### BTC V10 — proportional liquidity position view (experimental)

`GET /api/v1/liquidity/positions?pool_id=...` now derives each address's
proportional share of the pool's currently live, consensus-tagged native BTC
reserve UTXOs. `share_units` uses 8 decimal places (`share_scale=100000000`);
integer division rounds down, so a tiny remainder may remain unallocated.
The view is deterministic and is recomputed from the canonical UTXO set after
mining/reorgs. It is explicitly **not** a transferable LP token, does not
create a separate asset, does not promise swap-fee income, and does not enable
swaps. It is a read-only accounting view over address-bound BTC reserves.

A genuine AMM/DEX still requires a consensus-enforced second asset model,
per-asset conservation, pool pricing and slippage rules, fee accounting,
replay-safe transaction semantics, and adversarial consensus tests before any
swap endpoint can accept funds.

### BTC V11 — multi-asset UTXO foundation (experimental)

Transaction outputs now carry an optional `asset_id`; an omitted value remains
`btc:native` for legacy BTC outputs. Consensus validation enforces input/output
conservation separately for each asset, so one asset cannot be converted into
another by an ordinary transaction. Asset IDs are committed by transaction
hashes and signatures. Native liquidity operations remain BTC-only.

The wallet package can construct same-asset transactions from matching UTXOs,
and `GET /api/v1/wallet/assets?address=btc...` lists confirmed asset balances.
This is only the accounting/transfer foundation: there is no issuance registry,
asset minting authority, verified external token, AMM, bridge, LP token, or
executable swap. See `docs/MULTI_ASSET_UTXO_V11.md`. Synthetic non-native test
UTXOs validate the conservation rules; they are not real tokens or live funds.

### BTC V12 — deterministic AMM quote mathematics (experimental, read-only)

A standalone `internal/amm` package now implements overflow-safe constant-product
exact-input quote arithmetic with basis-point fees and caller-selected minimum-out
slippage bounds. Quotes explicitly set `execution_available=false`: the package
calculates math only and does not read consensus pool reserves, lock assets, mutate
UTXOs, settle swaps, issue LP shares, or create external-chain liquidity.

The BTC market summary and holder index now filter UTXOs and transfer volume to
`btc:native`; non-native token units can no longer inflate BTC holder balances or
native BTC volume. See `docs/AMM_V12.md` for formulas and limitations.

## BTC V13 — AMM state-machine prototype (not consensus-integrated)

V13 adds `internal/amm.Engine`: a deterministic in-memory prototype for
initial liquidity, proportional LP deposits, LP withdrawals, and exact-input
constant-product swaps with fees and minimum-output protection. It uses integer
arithmetic and tests atomic failure behavior. This engine is **not connected to
block consensus or UTXOs**, is not persisted, and does not create live/on-chain
markets or transferable LP tokens. See `docs/AMM_ENGINE_V13.md`.

### BTC V14 — checksummed AMM development snapshots (experimental)

The standalone AMM engine can now save and reload deterministic local snapshots
through `Engine.Save` and `amm.LoadEngine`. Snapshots use a versioned JSON
schema, sorted pool ordering, a SHA-256 integrity checksum, atomic replacement,
restrictive file permissions, and validation that LP owner balances sum exactly
to total shares. The node loads `data/amm-state.json` and exposes a read-only
`GET /api/v1/amm/state` endpoint with explicit `consensus_integrated=false` and
`execution_available=false` flags.

This is crash-resistant local development persistence only. It is not a chain
commitment, not reorg-aware consensus state, not proof of reserves, and not an
executable swap service. No public endpoint can mutate the AMM snapshot. A later
consensus milestone must encode pool operations in signed transactions and
rebuild pool state deterministically from the canonical chain before swaps can
be enabled.

## V15 — consensus-derived AMM pool registry (metadata only)

Signed transactions can register a pool pair and fee tier. Registration metadata
is committed by transaction and block hashes, validated during block acceptance,
and reconstructed from canonical block replay. Query it with
`GET /api/v1/amm/pools`. This is only a deterministic registry: it does not lock
reserves, create LP tokens, execute swaps, or prove any external asset backing.
See `docs/AMM_CONSENSUS_REGISTRY_V15.md` for the exact boundary.

### BTC V16 — consensus-locked two-asset AMM reserves (development milestone)

V16 adds signed `pool_fund` and `pool_close` actions for V15-registered pairs.
Funding locks both assets in canonical UTXOs tagged with `amm_reserve_pool_id`;
ordinary spends cannot consume these outputs. The initial implementation permits
one owner and one funding event per pool, and only a full close returning the exact
reserves to that owner. `GET /api/v1/amm/reserves` derives balances by scanning the
canonical UTXO set, not the local V13/V14 AMM snapshot. Funding and close actions
are committed by transaction signatures/IDs and block hashes and are rebuilt by
normal chain replay. See `docs/AMM_RESERVE_UTXO_V16.md`.

**V16 exclusions:** no LP tokens, no partial liquidity changes, no swaps, no fee
distribution, no external-chain verification or bridge backing. This is a
consensus-locked reserve primitive, not yet an executable DEX. Mainnet is not
deployed; do not accept real public funds.


### BTC V17 — consensus-validated AMM exact-input swaps (development prototype)

V17 adds signed `pool_swap` transitions for registered, funded pools. A swap
consumes the complete current reserve UTXO set, recreates the updated reserves,
checks one trader's inputs/outputs and enforces integer constant-product math
with the pool's fee. Updated balances are derived from the canonical UTXO set,
so block replay/reorg processing reconstructs the same reserve state.

**V17 exclusions:** no LP tokens, partial liquidity changes, fee distribution,
public swap-submission API, external-chain verification, or bridge backing.
This remains a local development prototype, not a deployed mainnet or audited
exchange. See `docs/AMM_SWAP_CONSENSUS_V17.md`.

## V18 canonical replay

`internal/core.ReplayCanonical` rebuilds consensus-derived state from genesis and
validates every candidate block. `ReplaceCanonical` evaluates a competing history
and only returns it when its cumulative work is strictly greater than the current
chain. The caller remains responsible for atomic persistence, mempool reconciliation,
concurrency control and crash-safe adoption; this helper is not a complete fork manager.

## V19 — LP share ownership prototype

See `docs/AMM_V19_LP_SHARES.md`. This release adds engine-level LP share transfer and accounting audits. These features are not yet consensus-backed UTXO assets; do not use for production funds.

### V20 — AMM canonical reserve-state audit

Added `Chain.AMMReservesChecked()` to derive reserve views from canonical UTXOs
while rejecting orphan pool tags, pair-asset mismatches, invalid reserve values,
malformed registrations, and integer overflow. See
`docs/AMM_V20_CONSENSUS_STATE_AUDIT.md`. This is state-integrity hardening, not
LP-token issuance or a claim of production liquidity.

## V21 — Consensus LP share UTXOs

V21 introduces deterministic pool-specific LP asset IDs, controlled initial
issuance from the first two-asset pool funding transaction, signed UTXO
transfers with strict supply conservation, and canonical LP supply/balance
views. See `docs/AMM_V21_CONSENSUS_LP_SHARES.md` for the consensus rules and
known limitations. Partial deposits/withdrawals and fee distribution remain
unimplemented; closure requires all shares to return to the reserve owner.

## V22 — additional liquidity and partial LP withdrawals

V22 adds consensus `pool_add` and `pool_remove` actions. Additional deposits
must provide both assets at the exact existing reserve ratio and mint LP shares
proportionally to the provider. Partial withdrawals burn the holder's LP UTXOs
and pay both assets in proportion to the burned share amount while recreating
all remaining reserve UTXOs. See `docs/AMM_V22_PARTIAL_LIQUIDITY.md`.

**V22 limitations:** a single reserve-custodian address still signs reserve
transitions; fee distribution, permissionless custody, cross-chain bridges,
public mainnet deployment, and production security audit are not implemented.

## V23 — canonical LP position accounting

V23 adds a checked LP-position query derived from canonical UTXOs. It reports
confirmed LP shares, total supply, and floor-rounded pro-rata claims on both
pool reserves. Fees retained in reserves by swaps are reflected in these
claims; separate fee-reward payouts/claims are not implemented. See
`docs/AMM_V23_LP_POSITION_ACCOUNTING.md`.

## V24 fee entitlement allocation foundation

V24 adds deterministic pro-rata allocation helpers for an independently verified fee amount using confirmed LP UTXO balances (`internal/core/fee_entitlements.go`). This is only an accounting preview: fees are not yet derived from canonical swap history, committed as consensus liabilities, or claimable as spendable UTXOs. See `docs/AMM_V24_FEE_ENTITLEMENT_FOUNDATION.md` for the explicit scope boundary and next consensus work.

## AMM V25 — consensus-derived fee ledger

V25 records swap fees in canonical chain state, deriving them from validated pool reserve transitions rather than caller-provided values. See `docs/AMM_V25_CONSENSUS_FEE_LEDGER.md`. The ledger is replay-derived and overflow-checked, but fees are not yet spendable: LP fee claims and pool-manager separation remain future consensus work.

### V26 AMM LP fee claims

V26 records swap-fee credits per LP owner at swap time and adds signed `pool_fee_claim` transactions that pay those credits into ordinary asset UTXOs. See `docs/AMM_V26_LP_FEE_CLAIMS.md` for consensus rules, dust handling, and deployment limitations.

### V27 — deterministic LP fee rounding

LP fee allocation now carries integer-division remainder forward per pool and
asset. A later swap distributes the carried amount with its newly accrued fee,
using canonical LP balances at that later swap. This prevents repeated small
swaps from permanently losing value to independent rounding. Remainders are
consensus-derived and restored by canonical replay. Fees earned while no LP
shares exist remain unallocated rather than being granted to later entrants.

## V28 — Canonical AMM custody audit

V28 adds deterministic `AuditAMMPool` / `AuditAMMPools` reports for reserve
custody, LP supply and balances, and fee liabilities/claims/remainders. The
report explicitly warns when custody is single-address or when multiple
addresses lack threshold authorization. This is an audit surface, not a
multisig or decentralized custody implementation; see
`docs/AMM_V28_CUSTODY_AUDIT.md`.
