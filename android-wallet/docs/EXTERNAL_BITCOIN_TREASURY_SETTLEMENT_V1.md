# External Bitcoin Mainnet Treasury Settlement V1

## Product rule

An outgoing payment to Bitcoin Core Mainnet is a treasury-funded external settlement, not a spend from the user's V31 UTXOs and not a bridge transaction.

The user's V31 account is debited by:

`total_debit = requested_external_amount + quoted_external_network_fee`

The external Bitcoin transaction is funded only from explicitly designated, spendable Bitcoin Mainnet treasury UTXOs. The Android wallet must never use the user's V31 UTXOs as Bitcoin Core inputs.

## Required transaction lifecycle

1. Resolve the selected network explicitly as Bitcoin Core Mainnet and validate the destination against Bitcoin Mainnet address/script rules.
2. Obtain a server-issued quote containing a unique quote ID, user/account ID, destination, amount in satoshis, fee in satoshis, total V31 debit, expiry, fee policy, and a treasury-reservation reference. Amounts are integer satoshis; no floating-point accounting.
3. On explicit user approval, atomically create a V31 ledger hold for amount + quoted fee and reserve sufficient eligible treasury UTXOs. The hold and reservation must be idempotent under a client request ID.
4. A dedicated trusted settlement worker constructs and signs the Bitcoin Mainnet transaction using treasury-controlled keys in a protected signer. It must not receive or export the user's private key.
5. Verify raw transaction structure, all inputs belong to the designated treasury, outputs match the approved destination/amount/change, actual fee is within the approved fee cap, signatures verify, and no input is reused or reserved elsewhere.
6. Broadcast directly to the configured Bitcoin Core Mainnet node. Persist the TXID and broadcast outcome before returning a pending result to the wallet. Never blindly resubmit after an ambiguous timeout.
7. Track the TXID against Bitcoin Core Mainnet. Mempool acceptance is pending, not final. Credit/settle the external payment only after the configured confirmation threshold and canonical-chain checks.
8. Finalize the V31 hold as a debit of amount + actual fee, and reconcile any fee difference according to the displayed quote/consent policy. If broadcast definitely did not occur, release both hold and UTXO reservation. If outcome is ambiguous, retain the hold/reservation until reconciled; do not refund and risk a double spend.

## Accounting invariants

- User available balance decreases by amount + fee as soon as the hold is committed; the held amount is visible separately.
- User's final debit is amount + actual external miner fee, subject to the fee cap and quote consent.
- Treasury BTC UTXOs fund the external Bitcoin transaction. Treasury inventory/liability accounting must record the outflow independently from the user's V31 ledger debit.
- Do not count the same treasury UTXO as available for two settlements.
- Never treat the V31 balance as a Bitcoin Core UTXO or claim the user's external BTC was spent.
- Never deduct the fee twice: the user's V31 ledger records one combined debit, while treasury accounting records the external BTC outflow and fee breakdown.
- Failed, expired, replaced, conflicted, or reorged transactions require explicit state transitions and reconciliation; a reorg must not silently mark a payment final.

## Suggested states

`quoted -> held_and_reserved -> signing -> signed -> broadcast_unknown | broadcast_pending -> confirming -> settled`

Failure branches:
- `rejected_before_broadcast -> released`
- `expired_before_broadcast -> released`
- `broadcast_unknown -> reconciliation_required`
- `conflicted_or_replaced -> reconciliation_required`
- `reorged -> confirming`

## API and security requirements

- The Android app requests a quote and submits an approved settlement intent; it does not hold treasury keys and does not call Bitcoin Core `sendrawtransaction` using user keys.
- Server-side quote, hold, reservation, signer job, TXID, confirmation tracker, and ledger transitions must be durable and idempotent.
- Signer authorization is limited to the exact approved settlement intent and reserved UTXOs.
- Enforce per-user limits, treasury hot-wallet limits, fee caps, destination binding, replay protection, audit events, and operational pause controls.
- The Android app displays requested amount, Bitcoin miner fee, total V31 debit, destination, Mainnet network, quote expiry, TXID, and confirmation state before/after approval.

## Scope and non-claims

This document defines the intended accounting and settlement contract. It does not implement the backend ledger, treasury signer, UTXO reservation, or Bitcoin broadcast. Until those components and end-to-end Mainnet tests exist, the Android app must keep external Bitcoin Mainnet sending disabled. Do not substitute Testnet or a V31 bridge.
