# V21 — Consensus LP share UTXOs (initial issuance and transfer)

This upgrade adds a pool-specific LP asset identifier derived with SHA-256 and a
`LPTokenPoolID` UTXO tag. The tag is part of the serialized transaction output,
so ownership and supply are rebuilt from the canonical UTXO set during replay.

## Issuance

The first `pool_fund` transaction must fund both registered assets and mint
exactly `floor(sqrt(reserve0 * reserve1))` LP base units. The multiplication and
square root use `math/big`; overflow, zero issuance, wrong asset IDs, missing
pool tags, multiple issuance attempts, and issuance to an address other than the
funding owner are rejected. The generic per-asset conservation rule permits
this one controlled mint path only.

## Transfers and supply checks

LP shares are ordinary signed UTXO assets after issuance. Transfers can split
and merge outputs, but must preserve the exact pool tag and full input supply.
The consensus transition rejects tag stripping, cross-pool relabeling, untagged
LP asset inputs/outputs, and minting from ordinary transactions. Confirmed
balances and total supply are derived from canonical UTXOs via
`LPSharesBalance` and `AMMReservesChecked`.

## Current limitations

- Additional liquidity deposits and partial LP withdrawals are not implemented.
- Full pool closure is currently supported only after all LP shares have been
  transferred back to the original reserve owner; closure consumes/burns every
  outstanding LP share and all reserve UTXOs. This conservative restriction
  avoids paying a single reserve owner while shares remain with other holders.
- LP fee distribution is not implemented.
- LP share issuance uses the initial geometric-mean formula; there is no minimum
  liquidity lock yet, so production deployment requires a reviewed economic
  design and a consensus activation plan.
- This is source-code functionality and tests, not a deployed network, audited
  consensus upgrade, bridge, DEX listing, or live liquidity.
