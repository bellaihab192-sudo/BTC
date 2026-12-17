# EVM Genesis Treasury Allocation

**Status:** approved allocation parameters; not yet activated or funded on-chain.

## Immutable allocation decision

The EVM genesis treasury is allocated **1,000,000 BTC** from the unallocated remainder of the original BTC network supply. This allocation is separate from, and must not reduce or reuse, the previously designated **5,000,000 BTC network liquidity reserve**.

| Supply bucket | BTC | Satoshis |
|---|---:|---:|
| Original network maximum supply | 21,000,000 | 2,100,000,000,000,000 |
| Existing network liquidity reserve | 5,000,000 | 500,000,000,000,000 |
| EVM genesis treasury allocation | 1,000,000 | 100,000,000,000,000 |
| Remaining supply outside those allocations | 15,000,000 | 1,500,000,000,000,000 |

The table is a protocol allocation specification, not evidence that these coins have already been issued, transferred, or funded.

## EVM network identity

- Production Chain ID: `5166209612270028405` (user-approved).
- Treasury asset: native BTC, with 8 decimal places.
- Genesis allocation: exactly `100000000000000` satoshis.
- Treasury destination: **unresolved**. Genesis must not invent an address or private key. The final destination and its control policy must be explicitly committed in the reviewed genesis configuration before activation.

## Consensus and accounting invariants

1. The 1,000,000 BTC allocation is a partition of the original 21,000,000 BTC maximum supply; it is not additional issuance.
2. The 5,000,000 BTC liquidity-reserve bucket remains distinct and unchanged.
3. Every satoshi has exactly one canonical spendable representation. The same allocation must never be spendable simultaneously as a BTC UTXO and as an EVM account balance.
4. If BTC UTXOs back EVM account balances, the transition must atomically debit/lock the canonical BTC source and credit the EVM treasury, with a durable replay-safe journal and deterministic reorg recovery. No credit may occur without the matching debit/lock.
5. Genesis state root, allocation commitment, destination account, and treasury control policy must be included in the reviewed consensus profile and covered by deterministic two-node and restart/reorg tests.
6. No treasury withdrawal, staking, exchange listing, bridge release, or trading worker may treat this allocation as funded until canonical state execution and all production gates pass.

## Activation gate

This document records the user's allocation decision only. It does **not** activate EVM execution, change the live BTC ledger, mint or transfer coins, create a treasury key, or authorize deployment. Activation remains blocked until the canonical BTC/EVM state transition is implemented and verified, the destination and access policy are fixed in genesis, and the required consensus, persistence, reorg, and two-node tests pass.
