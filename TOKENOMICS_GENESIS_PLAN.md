# BTC native asset issuance and genesis reserve plan

**Status: IMPLEMENTED IN BTC V10 CANDIDATE SOURCE; NOT YET DEPLOYED OR LIVE.**

This document records the requested monetary allocation for review before any
consensus change or public launch.


## Implementation update — BTC v10 candidate

The embedded node source now constructs a deterministic Genesis allocation of exactly 5,000,000 BTC (500,000,000,000,000 base units) to the verified treasury address. The allocation is represented by a Genesis transaction/output, inserted into the initial UTXO set, and included in the chain's initial `Issued` accounting. Subsequent block rewards are capped against the remaining 16,000,000 BTC budget by the existing 21,000,000 BTC consensus ceiling.

- Network identity: `btc-mainnet-v10`
- Canonical candidate Genesis hash: `bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31`
- Genesis reserve destination: `btc6a296345425b9f4f2d37b7124809986c01547ed7e40feb5c22e67a66d97f337d`
- Legacy height-zero state is backed up to `chain.json.pre-v10.bak` before migration; any populated legacy chain is rejected rather than silently reinterpreted.
- The package workflow runs the full Go test suite and builds the node before repackaging the source archive.

This is a candidate-source implementation, not proof of a deployed Genesis or spendable live reserve. The Mainnet services must complete their new v10 deployment, both nodes must report the same Genesis hash, and the wallet/site API, public P2P endpoint and RPC security must be verified before public launch.

## Requested monetary policy

- Native asset: `btc:native`
- Symbol: `BTC`
- Precision: 8 decimal places (1 BTC = 100,000,000 base units)
- Maximum supply ceiling: 21,000,000 BTC
- Genesis reserve allocation: 5,000,000 BTC (500,000,000,000,000 base units)
- Remaining maximum mining issuance budget: 16,000,000 BTC
- User-stated reference price: USD 64,000 per BTC; this is not a guaranteed market price.
- Arithmetic reference valuation of the requested reserve: USD 320,000,000,000. This is not proof of backing, market capitalization, or executable liquidity.

## Operator-supplied Genesis treasury destination

- Requested treasury address: `btc6a296345425b9f4f2d37b7124809986c01547ed7e40feb5c22e67a66d97f337d`
- Intended Genesis allocation: 5,000,000 BTC (500,000,000,000,000 base units)
- Address format check: passed (`btc` prefix followed by 64 lowercase hexadecimal characters).
- Supplied Ed25519 public key: `9a6a4ded5ac47485524e394213d7c5102adda4a26bccb343f4655e264a81b2fb`.
- Ownership/public-key derivation check: PASSED. SHA-256 of the raw 32-byte public key yields `6a296345425b9f4f2d37b7124809986c01547ed7e40feb5c22e67a66d97f337d`, matching the recorded `btc` treasury address exactly.
- Consensus activation: NOT ACTIVE. This records the requested destination only; it does not create a Genesis transaction, UTXO, reserve balance, or spendable funds.
- The wallet private key remains only with the operator. Never upload or publish it.

## Corrected integer-safe subsidy schedule

The current prototype has an empty height-0 genesis block. Its first rewarded
block is height 1, and `Reward(height)` currently halves at heights divisible
by 210,000. Therefore the first subsidy era contains 209,999 rewarded blocks
(heights 1 through 209,999), while later eras contain 210,000 blocks each.
The earlier draft incorrectly counted 210,000 rewards in the first era.

To preserve the existing halving boundary at height 210,000 and keep total
scheduled mining issuance at or below the 16,000,000 BTC budget, the largest
integer initial subsidy that fits is:

- Initial subsidy: 3,809,532,887 base units (38.09532887 BTC)
- Halving rule: `initial_subsidy >> (height / 210000)`
- First era: heights 1–209,999 (209,999 rewards)
- Second era: heights 210,000–419,999 (210,000 rewards)
- Subsequent eras: 210,000 rewards per era until integer subsidy reaches zero.
- Sum of all scheduled mining subsidies: 1,599,999,999,227,113 base units
  (15,999,999.99227113 BTC), assuming every permitted subsidy is claimed.
- Unused portion of the 16,000,000 BTC mining budget: 772,887 base units
  (0.00772887 BTC), due to integer truncation and the shorter first era.

Therefore:

- Genesis reserve: 500,000,000,000,000 base units
- Maximum scheduled mining issuance: 1,599,999,999,227,113 base units
- Combined maximum scheduled issuance: 2,099,999,999,227,113 base units
- Hard ceiling: 2,100,000,000,000,000 base units
- Headroom below ceiling: 772,887 base units

This schedule is a mathematical proposal, not an implemented consensus change.
The consensus implementation must enforce both per-block subsidy and the
global issuance ceiling. Unclaimed block subsidies do not become spendable.
Transaction fees are transfers of existing coins, not new issuance.

## Mandatory implementation requirements

1. Implemented in the v10 candidate source: a genesis allocation output for exactly 5,000,000 BTC to a treasury
   public key/address created in a controlled key ceremony. The public key is
   a required consensus input: without it, a deterministic spendable treasury
   output cannot be constructed. Never commit a private key, seed phrase, or
   signing secret to GitHub, Railway variables, logs, or chat.
2. Change the consensus subsidy constant to 3,809,532,887 base units and retain
   the current 210,000-block halving boundary.
3. Make genesis reserve value part of canonical issued-supply accounting and
   replay. Enforce that genesis allocation plus all claimed coinbase rewards
   never exceeds the 21,000,000 BTC hard ceiling.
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
contains a prior candidate genesis hash. The Railway environment is named
`testnet`. Latest deployments of the two node services and observer report
SUCCESS, but runtime logs show the second node's initial peer sync was reset
by the first node's public TCP proxy. Service startup alone does not prove
peer handshake, chain synchronization, consensus health, or public mainnet.

This proposal has no effect until implemented, tested, audited, and adopted by
all nodes under a new genesis identity.
