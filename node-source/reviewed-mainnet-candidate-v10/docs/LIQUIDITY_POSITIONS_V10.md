# BTC V10 — proportional liquidity position view

## Endpoint

`GET /api/v1/liquidity/positions?pool_id=<pool>` returns the canonical chain
height and tip hash plus address-level proportional reserve positions.

Each position includes:

- `address`: reserve UTXO owner address;
- `reserve_satoshi`: live native BTC reserve controlled by that address;
- `share_units`: proportional fraction scaled by `share_scale`;
- `share_scale`: 100,000,000 (8 decimal places);
- `utxo_count`: live reserve outputs attributed to the address.

The share fraction is `floor(owner_reserve * 100000000 / total_pool_reserve)`.
The calculation uses arbitrary-precision intermediate arithmetic and stable
address ordering. Rounding dust is not assigned to an arbitrary owner.

## Important scope

These are derived, non-transferable accounting units, not LP tokens. They do
not create an independently spendable asset, do not establish fee rights, and
do not enable a swap. The reserve remains native BTC UTXOs protected by the
existing signed `add`/`remove` consensus rules. Positions automatically reflect
the live UTXO set after confirmed spends and chain state changes.

## Validation

`go test ./...`, `go vet ./...`, and `go build ./cmd/node` are release checks.
This prototype is still not a deployed public mainnet and must not be used for
real funds or advertised as a live DEX.
