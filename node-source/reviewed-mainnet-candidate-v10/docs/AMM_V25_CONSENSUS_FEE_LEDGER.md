# AMM V25 — consensus-derived fee ledger

V25 extends the V24 allocation preview with a deterministic, consensus-derived fee ledger. After a `pool_swap` passes the existing AMM transition validator, block validation derives the input asset and gross input amount from the canonical reserve UTXO transition, computes `floor(amountIn * FeeBPS / 10000)`, and accumulates the result under `poolID|assetID` in `Chain.AMMFeeAccrued`.

## Consensus and reorganization properties

- The fee is not accepted from an RPC/API parameter or transaction-supplied fee field.
- The input asset is derived from the unique reserve increase; ambiguous or missing deltas are rejected.
- Arithmetic uses `big.Int` for multiplication and checks the accumulated `int64` liability for overflow.
- Fee state is committed only after the entire block validates, alongside the new UTXO state.
- `ReplayCanonical` reconstructs the ledger by replaying accepted swaps, so competing branches and reorgs do not inherit stale fee totals.
- The key format is `poolID|assetID`; values are base units.

## Scope boundary — not yet spendable

V25 records fees that remain in pool reserves. It does **not** yet create fee-claim UTXOs, validate claim transactions, distribute liabilities among LP holders, or remove the single-reserve-owner constraint. V24's deterministic LP allocation remains a preview only and must not be treated as a payable balance. Claim spending needs a separate consensus design that atomically consumes/replaces reserve UTXOs, proves LP ownership at the relevant snapshot, prevents duplicate claims, and handles transfers and reorganizations. Pool-manager separation also remains a later consensus change; no privileged manager key or external custodian is introduced here.

Mainnet deployment, external liquidity, bridges, and live DEX integrations remain unverified and are not enabled by this release.

## V27 fee-rounding carry-forward

V27 carries per-pool/per-asset integer allocation dust forward between swaps.
When LP holders exist, the next fee allocation distributes the new fee plus
prior remainder pro rata using canonical LP UTXOs. The undistributed integer
remainder remains recorded in `AMMFeeRemainder`; it is not silently discarded.
The remainder is consensus state rebuilt by canonical replay. Fees accrued when
no LP shares exist remain in the accrued pool ledger and are not assigned to a
future LP owner retroactively.
