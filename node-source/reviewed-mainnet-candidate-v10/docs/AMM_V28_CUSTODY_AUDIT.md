# Bitcoin BTC V28 — Canonical AMM custody audit

## Added

- `Chain.AuditAMMPool` reports reserves, LP supply and per-address LP balances
  from canonical UTXOs.
- Reserve custody addresses are listed in deterministic sorted order and
  classified as `unfunded`, `single-owner`, or `multiple-addresses`.
- Fee accrued, claimable fee totals and rounding carry are exposed per asset.
- `Chain.AuditAMMPools` returns a stable pool-ID ordered snapshot.
- Invalid reserve tags, non-positive reserve/LP UTXOs, and arithmetic overflow
  cause an explicit audit error.

## Important security boundary

This is an observability and release-readiness feature, not a multisig system.
Multiple reserve addresses do not prove threshold authorization. Existing pool
spend transitions still enforce their existing custody rules; V28 does not
claim decentralized reserve control, cross-chain bridges, external DEX depth,
or a deployed mainnet. A future multisig upgrade must add a consensus-defined
script/threshold authorization model before changing reserve-spend rules.
