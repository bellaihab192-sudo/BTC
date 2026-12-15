# BTC V16 — consensus-locked AMM reserve UTXOs

V16 extends the V15 signed pool registry with a narrow, canonical reserve
funding and full-close mechanism.

## Consensus transitions

- `pool_fund` spends ordinary UTXOs and creates outputs tagged with
  `amm_reserve_pool_id` for the selected, previously registered pool.
- Funding requires positive quantities of both registered assets, one funding
  owner, reserve outputs addressed to that owner, and a pool that is not already
  funded. The ordinary per-asset UTXO conservation rule still applies, so the
  transaction cannot convert BTC into another asset or mint a token.
- Tagged reserve UTXOs cannot be spent by ordinary transactions or by a
  different AMM action.
- `pool_close` must consume every reserve UTXO for the pool and return the exact
  two asset balances to the single reserve owner. It is deliberately a full
  close, not a partial LP withdrawal.
- The action and reserve tags are included in signed transaction serialization,
  transaction IDs, and block hashes. Canonical block acceptance creates the
  reserve UTXOs; chain replay rebuilds them from block history.

## Read API

`GET /api/v1/amm/reserves` scans the canonical UTXO set and reports each
registered pool's two reserve balances, UTXO count, chain height and tip hash.
The separate V13/V14 in-memory AMM engine is not used as the source of truth.

## Explicit exclusions

V16 does **not** issue LP tokens, allow proportional partial deposits or
withdrawals, execute swaps, calculate executable prices, distribute fees, or
verify external-chain assets/bridges. The first funder controls the entire
reserve and can close the pool in full. Until transferable LP shares and
consensus swap settlement are implemented and audited, do not describe this as
a functioning DEX or accept public deposits. This remains a development
consensus candidate, not a deployed mainnet.
