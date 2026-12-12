# BTC native asset issuance and genesis reserve plan

**Status: PROPOSAL ONLY — NOT ACTIVE CONSENSUS, NOT ISSUED, NOT A LIVE RESERVE.**

This document records the requested monetary allocation for review before any
consensus change or public launch.

## Requested monetary policy

- Native asset: `btc:native`
- Symbol: `BTC`
- Precision: 8 decimal places (1 BTC = 100,000,000 base units)
- Maximum supply ceiling: 21,000,000 BTC
- Genesis reserve allocation: 5,000,000 BTC (500,000,000,000,000 base units)
- Remaining maximum mining issuance budget: 16,000,000 BTC
- User-stated reference price: USD 64,000 per BTC; this is not a guaranteed market price.
- Arithmetic reference valuation of the requested reserve: USD 320,000,000,000. This is not proof of backing, market capitalization, or executable liquidity.

## Integer-safe candidate subsidy schedule

Keeping the 210,000-block halving interval, an initial subsidy of
3,809,523,816 base units (38.09523816 BTC) produces a total theoretical mining
subsidy of 1,599,999,999,990,000 base units (15,999,999.9999 BTC) when every
subsidy is claimed. The remaining 10,000 base units (0.0001 BTC) are left
unissued because subsidies are integer-divided by two at each halving.

Therefore:

- Genesis reserve: 500,000,000,000,000 base units
- Maximum scheduled mining issuance: 1,599,999,999,990,000 base units
- Combined maximum scheduled issuance: 2,099,999,999,990,000 base units
- Hard ceiling: 2,100,000,000,000,000 base units
- Headroom below ceiling: 10,000 base units

The consensus implementation must enforce both the per-block subsidy and the
global issuance ceiling. Unclaimed block subsidies do not become spendable.
Transaction fees are transfers of existing coins, not new issuance.

## Mandatory implementation requirements

1. Add a genesis allocation output for exactly 5,000,000 BTC to a treasury
   public key/address created in a controlled key ceremony. Never commit a
   private key, seed phrase, or signing secret to GitHub, Railway variables,
   logs, or chat.
2. Change the consensus subsidy constant to 3,809,523,816 base units and retain
   the 210,000-block halving interval.
3. Enforce that replayed canonical chain state never exceeds the 21,000,000 BTC
   hard ceiling, including genesis allocation plus all claimed coinbase rewards.
4. Update the genesis hash, network ID, consensus tests, node configuration,
   wallet network parameters, explorer identity and every peer configuration.
5. Treat this as a consensus-breaking genesis reset. Existing candidate-chain
   databases must not be reused or silently migrated; preserve backups and
   require an explicit operator-approved reset procedure.
6. Add tests for exact genesis reserve, subsidy at each halving boundary,
   cumulative issuance, unclaimed rewards, overflow, replay, reorgs and
   rejection of over-issuance.
7. Publish the treasury address and genesis transaction only after the
   genesis block is reproducibly built and independently verified.
8. Do not label the reserve funded or liquid until the canonical chain exposes
   the genesis output and independent nodes verify it.
9. Do not enable external-chain deposits, withdrawals or swaps merely because
   the native reserve exists. Each external network still needs its own audited
   adapter/custody or verification model and funded market.

## Current-state warning

The current candidate manifest still specifies a 50 BTC initial reward and
contains a prior candidate genesis hash. The running Railway environment is
named `testnet`; successful service deployments do not establish a public
mainnet launch. This proposal has no effect until implemented, tested, audited,
and adopted by all nodes under a new genesis identity.
