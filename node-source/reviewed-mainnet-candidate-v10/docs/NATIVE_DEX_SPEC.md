# Native DEX and on-chain liquidity: consensus specification (implementation gate)

This document defines the next protocol stage. It is a specification, **not a claim that a DEX or funded liquidity pools are already running**.

## 1. Non-negotiable source of truth

Pool reserves, LP-share supply, swap amounts, fees and pool nonces must be deterministic consensus state derived from blocks. An HTTP API/indexer only reads that state; it must never create reserves, prices, trades or balances. A pool is liquid only after assets have actually been deposited in valid on-chain transactions.

## 2. Required prerequisite: more than one asset

The current chain's UTXO output contains only `{value,address}` and therefore represents only the native BTC asset. A BTC/BTC pool is meaningless. A real DEX requires a consensus-defined asset identifier on every spendable output, an asset registry, issuance/burn rules for non-native assets, and conservation checks per asset. External assets must be represented by a separately verified bridge/custody mechanism; a ticker string or API declaration is not backing.

Before DEX activation, upgrade UTXOs to carry `asset_id`, define `NATIVE = btc:native`, and enforce per-asset input/output conservation. Migration must be a versioned hard fork with activation height and replay protection.

## 3. Pool state

Each pool is identified by the lexicographically sorted pair `(asset0, asset1)` plus a fee tier. Consensus state:

- `pool_id`, `asset0`, `asset1`, `fee_bps`
- `reserve0`, `reserve1` (integer base units)
- `lp_total_supply` and LP balances
- monotonic `nonce` and creation/last-update heights

Pools with either reserve equal to zero are not tradable. No admin may arbitrarily set reserves. Reserves change only through valid add/remove/swap operations.

## 4. Operations and deterministic arithmetic

`AddLiquidity`: transfer both assets from the provider into pool custody. Initial shares are `isqrt(amount0*amount1)`; subsequent shares are the minimum proportional contribution relative to existing reserves. Reject zero amounts, overflow, and deposits that mint zero shares. Excess contribution must be refunded or explicitly represented as unused input.

`RemoveLiquidity`: burn LP shares and return `floor(shares*reserve/total_shares)` of each asset. Reject zero shares and any operation that would violate minimum reserve rules.

`SwapExactIn`: for input reserve `x`, output reserve `y`, input `a`, and fee `f` basis points:

`a_fee = floor(a * (10000-f) / 10000)`

`out = floor(a_fee * y / (x*10000 + a*(10000-f)) * 10000)`

Implementation must use checked wide-integer arithmetic (or `math/big` in validation) and reject overflow, zero output, insufficient reserves, invalid asset direction, and slippage above the user's `min_out`. Update reserves by the full input and subtract output. Fee remains in the pool unless a separately specified fee-accounting rule is activated.

All calculations use integer base units only. No floating point is permitted in consensus.

## 5. Transaction authorization

Pool operations must be included in the block's canonical transaction serialization and signed by the owner of the inputs/LP shares. Validators independently execute operations in block order against a temporary state; any invalid operation invalidates the entire block. State roots or equivalent commitments must include pool state. Reorgs must roll back pool state atomically with UTXOs.

## 6. Price and market data

Spot price is a derived ratio of reserves and is manipulable. Public APIs must expose reserve amounts, pool height, block hash, fee tier, swap volume and TWAP windows separately. A reference price may be published only from a specified time-weighted calculation over finalized observations with minimum liquidity/volume thresholds. Label spot, TWAP and external reference prices distinctly. Never infer USD price from native supply.

## 7. Exchange discovery

Publish a stable chain ID, native asset ID, decimals, genesis hash, finality/reorg policy, RPC methods, pool event schema and REST endpoints. Indexers can discover all pools and verify every reserve update against block data. Centralized exchanges still choose whether to list the asset; public APIs cannot compel a listing or guarantee liquidity on an exchange.

## 8. Security and activation gates

Do not activate mainnet DEX until: asset-aware UTXO consensus; signed operation encoding; checked arithmetic; deterministic replay tests; reorg tests; fuzzing; independent implementation test vectors; bridge risk model (if wrapped assets are supported); audit; and a funded public testnet have passed. Test pools must be clearly labeled testnet and must never be reported as mainnet liquidity.

## 9. Implemented native BTC reserve layer (current development milestone)

The current implementation now supports **native-coin-only liquidity designation**, not a two-asset DEX:

- `TxOutput.liquidity_pool_id` tags an actual BTC UTXO as reserve for a named pool bucket.
- `Transaction.liquidity_action` is either `add` or `remove`; `liquidity_pool_id` binds the operation to that bucket and is covered by the transaction ID and input signatures.
- Block validation enforces that ordinary transactions cannot silently spend tagged reserves. `add` consumes ordinary BTC inputs and creates tagged reserve outputs. `remove` consumes only tagged outputs from the same pool and returns ordinary BTC outputs.
- Reserve totals are rebuilt from canonical UTXOs on replay/restart; no API-supplied reserve numbers are trusted.
- `GET /api/v1/liquidity/reserves` and `GET /api/v1/market/pools` expose the on-chain native reserve totals, chain height and tip hash.
- `GET /api/v1/liquidity/pool?id=...` returns one pool's BTC reserve and backing output count.
- `GET /api/v1/liquidity/utxos?pool_id=...` returns the exact tagged UTXOs backing a pool, sorted by outpoint.
- `POST /tx` accepts signed transactions into the node's local development mempool; `/mine?address=...` includes pending transactions.
- Coinbase outputs are explicitly barred from reserve tagging; coinbase transaction IDs are checked rather than silently rewritten, and duplicate transaction IDs within a block are rejected.
- Store reload reconstructs reserve totals by replaying and validating blocks; it does not trust a persisted reserve counter.
- Signature verification now clones transaction input slices before clearing signature fields for the signing preimage. This prevents validation from mutating the signed transaction after its ID and block hash have been committed. A persistence/replay test covers this regression.

This proves the reported reserve is BTC actually represented by unspent, tagged outputs in the current chain state. It does **not** yet implement LP shares, swaps, an exchange price, or a BTC/other-asset market. Pool labels are reserve-accounting buckets, not claims that a trading pair exists. USD price remains unavailable until real trades against a quote asset are implemented and occur.
