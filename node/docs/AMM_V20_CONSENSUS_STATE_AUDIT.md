# Bitcoin BTC V20 — AMM canonical reserve-state audit

V20 hardens the read path for AMM reserves. `Chain.AMMReservesChecked()` now
rebuilds the reserve view from the canonical UTXO set and rejects:

- reserve tags that point to a pool absent from the canonical registry;
- reserve UTXOs whose asset is not one of the pool's registered pair;
- non-positive reserve outputs and signed 64-bit reserve aggregation overflow;
- malformed pool registry identity or non-canonical asset ordering.

The legacy `AMMReserves()` method remains for source compatibility, but returns
`nil` if the checked audit fails. RPC, wallet, explorer and DEX integration code
should use `AMMReservesChecked()` and propagate its error rather than displaying
partial or fabricated balances.

## Explicit limitations

This release does **not** claim native LP-token consensus, multi-provider pool
custody, partial liquidity withdrawals, token issuance, a production bridge, or
live external liquidity. Current consensus pool funding is still single-provider
and pool reserve UTXOs remain controlled by the funding owner's key. LP shares
in the separate AMM engine remain a development-layer feature, not UTXO assets.
These gaps must be resolved before any production mainnet or public DEX launch.
