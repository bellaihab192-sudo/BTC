# Cross-chain liquidity and trading design (v3 roadmap)

## Non-negotiable distinction
The native coin is an on-chain asset on this chain. That fact alone does not create
external liquidity, exchange listings, or a redeemable representation on another chain.
External liquidity exists only when identifiable assets are deposited into a pool,
held by a custodian, or locked under a verifiable cross-chain protocol. Balances and
quotes must never be fabricated or represented as reserves.

## Target architecture

1. **Native chain / settlement**: consensus-validated UTXO transfers, fees, finality
   policy, and persistent chain state.
2. **DEX settlement**: a consensus-enforced swap/pool transaction format or a
   separately audited smart-contract execution layer. A web API or database table
   is not an on-chain DEX.
3. **Cross-chain adapters**: one adapter per supported chain, each specifying its
   finality rules, transaction verification, asset identifiers, deposit/withdrawal
   flow, and incident pause mechanism.
4. **Bridge security**: prefer trust-minimized verification where feasible. Any
   multisig, federation, or custodian must disclose its trust assumptions, signer
   set, limits, and recovery process. Never mint wrapped assets without proof that
   the corresponding reserve is locked.
5. **Atomic swaps**: support only pairs where both chains expose compatible hash/time
   lock primitives and where refund paths and timeout margins are formally tested.
6. **External exchanges**: centralized exchange trading requires independent listing
   approval, market makers, deposits/withdrawals integration, and funded order books.
   It cannot be switched on by this node's software alone.

## Reserve accounting requirements
Every pool/bridge must expose, at minimum:
- chain ID and canonical asset ID;
- reserve amounts read from verified chain state;
- liabilities / wrapped supply;
- pending deposits and withdrawals;
- proof or method used to verify reserves;
- last verified block and finality depth;
- pause status and administrator / governance controls.

For a fully collateralized wrapped asset, outstanding wrapped supply must never
exceed the verifiably locked reserve, after accounting for fees and pending transfers.
A mismatch pauses minting and withdrawals rather than inventing collateral.

## Rollout gates
- Gate A: finish native-chain consensus hardening and independent tests.
- Gate B: specify and implement a consensus-enforced swap/pool primitive; audit it.
- Gate C: deploy a testnet pool and exercise deposits, swaps, withdrawals, reorgs,
  insolvency, and emergency pause.
- Gate D: integrate one external chain at a time, beginning with a testnet adapter.
- Gate E: fund audited mainnet pools and publish reserve accounting before announcing
  live liquidity.
- Gate F: pursue centralized exchange listings separately.

## Current v2 code status
The supplied code is an educational Go prototype using Ed25519, JSON transaction IDs,
a fixed proof-of-work difficulty, and TCP snapshot exchange. It does not yet contain
consensus-enforced DEX pools, bridge verification, HTLC scripts, production mempool,
retargeting, or exchange integrations. Consequently it must not be described as
having live cross-chain liquidity.

## v3 Alpha public market-data API
The node now exposes exchange/indexer-friendly read endpoints:
- `GET /api/v1/market/summary`: chain/asset identifiers, supply, UTXO and holder
  counts, transaction count, observed non-coinbase output volume, and explicit
  price/liquidity status.
- `GET /api/v1/market/holders`: current UTXO-derived balances (top 100).
- `GET /api/v1/market/pools`: currently an empty array until pools are consensus
  enforced and funded.
- `GET /api/v1/market/price`: returns HTTP 503 until a verified market exists.

These are discovery/data interfaces, not a DEX. They intentionally do not infer
USD value from supply, fabricate pool reserves, or publish a synthetic price.

## BTC native identity

The native asset is identified as `btc:native` with ticker `BTC`, address prefix `btc`, and network ID `btc-mainnet-1`. The current network manifest is a candidate specification and is not proof of deployment or exchange listing. Cross-network representations must be backed by verifiable BTC locked on the canonical chain and require independent chain-specific bridge security; no generic contract can safely make BTC available on every chain automatically.
