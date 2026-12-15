# BTC V12 — AMM quote mathematics (experimental)

## Scope

`internal/amm` provides deterministic constant-product exact-input quote math.
It accepts a pool snapshot supplied by its caller, validates distinct asset IDs,
positive reserves, fee basis points, amount, direction and slippage, and computes
an integer quote using arbitrary-precision intermediate arithmetic.

For input amount `x`, input reserve `X`, output reserve `Y`, and fee `f` basis
points, the implementation computes:

- `effectiveNumerator = x * (10000 - f)`
- `amountOut = floor(effectiveNumerator * Y / (X * 10000 + effectiveNumerator))`
- `minimumAmountOut = floor(amountOut * (10000 - slippageBps) / 10000)`

The fee amount is reported as `x - floor(effectiveNumerator / 10000)`. This
integer rounding convention is deterministic. Quotes that round to zero are
rejected. The result sets `execution_available=false` by design.

## Market data correction

The BTC market summary, holder count, holder balances, native UTXO count, and
observed transfer volume now include only outputs whose resolved asset ID is
`btc:native`. This prevents synthetic or future token units from being presented
as native BTC balances or BTC transfer volume.

## Not implemented

This package is not a DEX and is not wired to consensus state. There is no
consensus-enforced two-asset pool, pool creation, swap transaction type, reserve
locking for both assets, fee collection, LP token issuance/redemption, TWAP,
MEV protection, oracle, bridge, token registry, or external-chain verification.
A caller-provided reserve snapshot is not proof of funded liquidity. Do not
advertise a quote as executable or use it to accept deposits. Production swaps
require a separately specified and audited consensus transition and adversarial
reorg/double-spend tests.
