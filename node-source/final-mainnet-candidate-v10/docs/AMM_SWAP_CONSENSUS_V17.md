# BTC V17 — consensus-validated AMM exact-input swaps

V17 adds a `pool_swap` transaction action for an already registered and funded
V15/V16 pool. The action is part of the signed transaction serialization and
therefore committed by the transaction ID and containing block hash.

## Transition rules

- The transaction must consume the complete current reserve UTXO set for the
  selected pool and recreate exactly two positive reserve balances.
- Reserve outputs retain the same pool tag and reserve-owner address.
- Trader inputs must belong to one address; non-reserve outputs return to that
  trader. The other reserve owner's signature is required for the reserve UTXOs.
- Exactly one asset reserve increases and the other decreases. Trader input,
  change, and output amounts must reconcile with those reserve deltas.
- Output amount is checked using integer-floor constant-product exact-input
  math: `amountOut = floor(amountIn*(10000-feeBPS)*reserveOut /
  (reserveIn*10000 + amountIn*(10000-feeBPS)))`.
- Arbitrary-precision intermediate arithmetic prevents multiplication overflow.
- The ordinary per-asset UTXO conservation checks remain in force.

Because swaps are applied as ordinary canonical block UTXO transitions, replay
and reorganization rebuild the pool balances from the accepted chain. The
`GET /api/v1/amm/reserves` view reports those UTXO-derived balances.

## Explicit limitations

V17 does not add LP tokens, proportional partial deposits/withdrawals, protocol
fee distribution, a user-facing swap submission API, external-chain light
clients, bridge backing, or a production mempool policy. A funded pool requires
both assets to be valid spendable UTXOs on this candidate chain; this does not
magically create or verify USDT/ETH on external networks. The project remains a
local development prototype and is not a public mainnet or audited exchange.
