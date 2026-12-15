# AMM V19 — LP share ownership prototype

## Included

- Engine-level LP share transfers between holders.
- Balance and total-supply audit (`Engine.Audit`).
- Overflow, insufficient-balance, zero-amount, and self-transfer checks.
- Tests for successful transfer, conservation of total shares, and rejected transfers.

## Important consensus boundary

This release extends `internal/amm.Engine`, which is an in-memory development/conformance state machine. LP shares in this engine are **not** yet native consensus assets, signed UTXO transactions, or persisted canonical state. The consensus AMM path in `internal/core` still supports pool registration, initial reserve funding, full close, and swaps; it does not yet support consensus LP mint/burn/transfer or partial withdrawals. Do not advertise V19 as production-ready liquidity or deploy it with real funds.

## Required next consensus upgrade

Implement deterministic LP asset identifiers, reserve-wide atomic add/remove transactions, share mint/burn authorization derived from pre-state reserves and supply, canonical UTXO accounting, reorg replay tests, and wallet signing/display before enabling partial liquidity on a public network.
