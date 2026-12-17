# AMM V24 — LP fee entitlement allocation foundation

V24 adds deterministic, integer-safe allocation of an externally verified fee amount across confirmed LP share balances. Balances are read from canonical LP-tagged UTXOs, allocation order is stable, arithmetic uses big integers, and rounding dust remains unallocated. The implementation rejects negative fees, invalid balances, empty supply, and supply/allocation overflow.

## Important scope boundary

This is an allocation foundation and preview only. It does **not** yet derive accrued fees from canonical `pool_swap` history, persist fee liabilities in consensus state, issue fee-claim UTXOs, validate claim transactions, or make rewards spendable. No fee amount supplied by an API caller should be represented as on-chain accrued fees. A subsequent consensus upgrade must derive fee deltas during block validation/replay, commit per-pool/per-asset liabilities, and validate claims atomically against those liabilities.

The V23 reserve model still has a single reserve custodian. This version does not remove that constraint or provide production wallet liquidity APIs. Mainnet deployment and externally funded liquidity remain unverified and are not enabled by this code.
