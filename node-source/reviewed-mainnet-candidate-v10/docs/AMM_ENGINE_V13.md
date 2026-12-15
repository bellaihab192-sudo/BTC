# BTC V13 — AMM state-machine prototype

V13 adds a deterministic, mutex-protected in-memory AMM state machine in
`internal/amm/engine.go` for conformance testing and integration development.

## Implemented

- Initial pool creation for two distinct asset IDs.
- LP share minting using integer square root of the initial reserve product.
- Subsequent liquidity deposits only at the exact current reserve ratio; this
  prevents silently donating one side of a non-proportional deposit.
- LP share balances per provider and proportional withdrawals.
- Exact-input constant-product swaps with fee accounting and caller-supplied
  minimum output protection.
- Integer arithmetic (`math/big`) for products and divisions, plus reserve and
  share overflow checks.
- Failed operations leave pool state unchanged; snapshots return copies.

## Critical integration boundary

This engine is **in-memory only**. It is not called by block validation, does
not create or spend UTXOs, does not persist pool state, and does not issue
consensus-recognized LP tokens. A successful unit test is not an on-chain swap.
The existing chain liquidity mechanism remains native-BTC reserve accounting;
this engine must not be presented as live network liquidity.

Before production integration, the protocol still needs a reviewed consensus
state transition for pool creation/deposit/swap/withdrawal, deterministic pool
state reconstruction during reorgs, authenticated asset issuance/bridge
verification, fee and rounding rules, replay protection, resource limits,
property/fuzz tests, and independent security review.
