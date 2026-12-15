# Bitcoin BTC V27 — LP fee rounding carry

## Consensus behavior

- Fee amounts continue to accrue from the canonical AMM reserve delta.
- Each pool/asset has a consensus `AMMFeeRemainder` value.
- On each swap, the current fee plus any prior allocation remainder is allocated
  pro rata over LP balances derived from the canonical UTXO set at that swap.
- Integer division dust left by that allocation is stored for a later swap.
- If no LP shares exist at the swap, no fee entitlement is created for later
  entrants; the fee remains in the pool's accrued ledger.
- The remainder map is updated transactionally with the block and is rebuilt
  by canonical replay, so rejected blocks and reorganizations do not retain
  partial accounting changes.

## Scope and limitations

This upgrade improves fee accounting; it does not decentralize reserve custody.
The existing AMM validation still requires one reserve owner for funding,
liquidity changes, swaps, and closure. It also does not create external DEX
liquidity, bridges, a deployed mainnet, or a security audit.
