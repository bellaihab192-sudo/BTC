# V15 — Consensus-derived AMM pool registry

V15 adds a narrow, deterministic pool-registration event to signed transactions.
The event fields are part of the transaction serialization, transaction ID,
input signing preimage, and containing block hash. A block is rejected when the
registration metadata is malformed, uses non-canonical asset ordering, exceeds
the fee policy (0–1000 bps), uses an unknown action, or reuses a pool ID already
registered in canonical history or earlier in the same block.

The chain's `AMMPools` index is derived only while accepting blocks. The normal
chain loader rebuilds it by replaying blocks from genesis, so local AMM JSON
snapshots cannot create or modify canonical registrations. Query registrations
through `GET /api/v1/amm/pools`; each item identifies the registration transaction
and block height.

## Strict boundary

This milestone registers pool identity and pair/fee configuration only. It does
**not** lock two asset reserves, prove token issuance/backing, mint transferable
LP tokens, execute swaps, distribute fees, or make the separate V13/V14 AMM
engine canonical. A registration is not evidence of liquidity. Existing native
BTC reserve UTXOs are still a distinct mechanism and do not automatically fund
these multi-asset pools.

The next consensus milestone must define atomic UTXO reserve accounting for
both assets, LP share issuance/burn, swap settlement and fee accounting, plus
reorg/replay tests before any execution endpoint can be enabled.
