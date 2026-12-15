# AMM V26 — LP Fee Claims

V26 upgrades the V25 consensus fee ledger into owner-specific, spendable fee credits.

## Consensus behavior

- On each accepted `pool_swap`, the node derives the fee and input asset from the reserve UTXO transition, as in V25.
- Before applying the swap's UTXO changes, it snapshots the canonical LP-token UTXOs and allocates the fee pro rata to their current owner addresses. Integer division dust remains in the outstanding aggregate ledger and is not assigned to an address.
- Credits are keyed by `poolID|assetID|address`. A later LP transfer does not move previously earned credits.
- A `pool_fee_claim` transaction must spend exactly one LP UTXO, return the exact LP amount to the same owner, and create one payout UTXO in one of the pool's reserve assets to that same owner.
- The payout cannot exceed that address's accrued credit. The consensus ledger and address credit are reduced atomically with the accepted block. Replaying canonical blocks rebuilds both maps, so reorganizations roll back claims and accruals consistently.
- Claims are ordinary spendable UTXOs after confirmation; they are not wallet-side balances or preview-only records.

## Transaction metadata

`AMMAction="pool_fee_claim"`, `AMMPoolID`, and `AMMFeeAsset` identify the pool and payout asset. The transaction must be signed by the LP UTXO owner using the normal input signature rules.

## Limits

- This implementation uses the existing single-owner-per-LP-UTXO model; no separate pool manager or multi-signature governance has been introduced.
- Allocation dust remains unclaimable in the aggregate ledger; no redistribution rule is defined yet.
- A swap performed when no LP-token UTXOs exist accrues to the aggregate ledger but creates no owner credit.
- This is local consensus code and tests, not a deployed public network, audited protocol, external bridge, DEX listing, or proof of external liquidity. Nodes running incompatible consensus versions must coordinate an activation height before any shared network upgrade.
