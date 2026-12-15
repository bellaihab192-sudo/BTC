# BTC V22 — consensus additional deposits and partial LP withdrawals

V22 extends the canonical UTXO AMM transition validator with two actions:

- `pool_add`: consumes every current reserve UTXO, adds both registered assets
  from one provider, recreates the reserves under the existing reserve owner,
  and mints pool-tagged LP UTXOs to that provider. The added amounts must match
  the pre-existing reserve ratio exactly; LP issuance is the minimum of the
  two integer proportional calculations, and mismatched ratios are rejected.
- `pool_remove`: consumes every current reserve UTXO and LP UTXOs belonging to
  one holder, burns the supplied shares, pays the floor-proportional amount of
  both assets to that holder, and recreates the remaining positive reserves.
  A withdrawal that rounds either asset to zero or burns all outstanding shares
  is rejected; full closure remains the separate `pool_close` action.

Both actions are deterministic consensus transitions. Existing transaction
signature verification authenticates each input independently, so a provider
and the reserve custodian must both authorize an operation when they are
separate parties. Existing per-asset input/output conservation remains active.

## Important limitations

- Each pool still has one reserve-custodian address; that address must sign every
  add, remove, and swap that consumes/recreates the complete reserve set.
- There is no fee distribution to LP holders, no LP governance, and no bridge.
- The exact-ratio rule intentionally rejects deposits with rounding dust.
- Integer floor rounding on withdrawals leaves residual dust in the pool.
- This is a development implementation, not an audited protocol or deployed
  mainnet. Do not deposit real funds.
