# BTC V11 — multi-asset UTXO foundation (experimental)

## Consensus data model

Each transaction output now has an optional `asset_id`. An omitted identifier
continues to mean `btc:native`, preserving the serialized representation of
legacy BTC outputs and the existing candidate genesis identity. New asset IDs
must be 3–96 characters, contain a namespace separator (`:`), and use only
lowercase ASCII letters, digits, colon, dash, underscore, or dot.

Transaction validation totals inputs and outputs independently for every asset
identifier. An output may only be funded by inputs carrying the same asset ID;
excess output value for any asset is rejected. Asset IDs are included in the
transaction JSON, transaction ID, block commitment, and signed input payload.
Native BTC liquidity actions remain restricted to `btc:native`.

## Wallet and query support

- `Chain.AssetBalance(address, assetID)` returns a confirmed balance for one
  exact asset identifier.
- `Chain.FindAssetUTXOs(address, assetID)` returns only matching UTXOs.
- `Wallet.CreateAssetTransaction(...)` selects only matching-asset UTXOs and
  creates same-asset change. It does not issue or mint assets.
- `GET /api/v1/wallet/assets?address=btc...` lists the address's confirmed
  asset balances as base units.

## Explicit limitations

This release does **not** define an asset issuance authority, mint/burn policy,
asset metadata registry, decimals/symbol registry, freeze controls, or
cross-chain proof verification. The tests construct a synthetic non-native
UTXO to exercise transaction conservation; this is not evidence that an
externally issued token exists or is spendable on a deployed network. There is
still no AMM, LP token, swap execution, bridge, or external-chain liquidity.

The consensus serialization rules changed for transactions that use the new
`asset_id` field. Although legacy omitted-field BTC transaction encoding is
preserved, V11 is a candidate software upgrade and must be deployed only with
an explicit activation/network-upgrade plan. Do not mix binaries with
incompatible consensus rules on a public network.
