# Bitcoin Mainnet wallet address and balance migration V1

Status: implementation contract; no keys, balances, or transactions are changed by this document.
Canonical node source: V31 on `main`. This migration must not modify consensus, genesis, existing V31 transaction IDs, or historical addresses.

## User-visible target

Every account receives a standard Bitcoin Mainnet address derived from a Bitcoin-compatible secp256k1 key and standard Bitcoin script/address format. Existing V31 addresses remain available as legacy identities/history references during migration; they are not relabeled as Bitcoin addresses.

The existing BTC ledger balance remains attached to the same stable account UUID. The account's active receive address changes only after the new Bitcoin identity has been generated, persisted securely, and ownership-verified. The balance is not copied into a second spendable balance row.

## Critical asset distinction

V31 currently derives `btc...` addresses from Ed25519 public keys and validates UTXO spends with Ed25519 signatures. Those outputs are V31 chain outputs, not Bitcoin Core Mainnet UTXOs. A V31 ledger balance or V31 UTXO cannot be spent by Bitcoin Core merely by deriving a new secp256k1 address.

Therefore migration has two explicit, non-interchangeable modes:

1. **Account/address migration (ledger continuity):** retain the same account UUID and the same single BTC ledger balance; add a verified Bitcoin Mainnet address as the account's active external-chain identity. This changes the account's receive destination but does not manufacture external BTC. The balance remains a V31 liability/accounting balance until backed and settled on Bitcoin Mainnet.
2. **On-chain BTC migration:** only for funds that are proven to exist as spendable Bitcoin Mainnet UTXOs under keys controlled by the migration operator. Spend those exact old-chain UTXOs in a Bitcoin transaction to the new address, pay the network fee, and wait for the configured confirmation threshold. Record the TXID and source/destination outpoints. Never treat an internal V31 UTXO as an external Bitcoin input.

No code path may silently convert mode 1 into mode 2, mint external BTC, or represent an internal balance as a confirmed Bitcoin Core balance.

## Identity and ledger invariants

- Stable `account_id` and user ownership do not change.
- Existing V31 Ed25519 key, address, UTXOs, balance postings, and transaction history remain immutable and recoverable.
- New Bitcoin key material is secp256k1 and generated/restored with a reviewed Bitcoin wallet library and explicit derivation path/script type. Never reuse an Ed25519 seed as a Bitcoin private key.
- Private keys/seed phrases/WIF never enter application database, logs, analytics, or API payloads. Android key material remains device-side in platform-backed secure storage; backup/restore must be explicitly designed and tested.
- Link new address only after challenge-response proof of control, network/checksum/script validation, and uniqueness checks.
- A single account balance must not be duplicated between old and new addresses. Address records point to one account; they are not separate balance accounts.
- The canonical BTC asset remains `btc-native`, 8 decimals. Do not create an extra asset or duplicate ledger posting to simulate transfer.
- Show separate values for V31 internal balance, externally verified Bitcoin UTXOs, pending migration, and spendable external BTC. Do not add internal and external mirrors together.

## Required database implementation

BTC1 already has the append-only `ledger_accounts`/`ledger_postings` model and Bitcoin Mainnet deposit-address/UTXO tables. Before writing a migration, inspect the exact current schemas and add an additive migration for:

- `wallet_network_identities`: UUID, account_id, network_id, address, script_pub_key, address_type, public_key, derivation_path/key-origin metadata, verification state/timestamp, active/superseded status, created_at.
- `wallet_address_migrations`: immutable migration ID, account ID, old V31 address, new Bitcoin address, mode, status, requested/approved timestamps, idempotency key, source/destination evidence, TXID, confirmation/reorg data, and audit references.
- Unique active address per (account_id, network_id) and globally unique active address per network.
- A transactionally enforced state transition that never modifies or duplicates historical ledger postings.

Do not implement this schema until checking the full existing BTC1 table definitions and constraints; do not rerun or rewrite migrations 014 or 026–034.

## Migration state machine

`requested -> new_key_created -> proof_verified -> approved -> (ledger_identity_switched | onchain_tx_prepared) -> (broadcast -> confirming -> confirmed) -> completed`

- Address-only migration completes by atomically switching the active receive identity while retaining the one existing ledger balance unchanged.
- On-chain migration requires a real Bitcoin Core Mainnet input inventory, confirmed spendable inputs, source-wallet ownership, fee quote and cap, exact destination script, user/operator approval, PSBT signing, finalized transaction verification, durable raw transaction/TXID persistence before broadcast, idempotent broadcast, and confirmation/reorg observer.
- Any missing key proof, UTXO proof, fee approval, signer binding, or database transaction aborts without switching or consuming the old identity.
- Old V31 address remains read-only for history and old-chain spend handling. Do not delete it or discard its private-key recovery path.

## Required tests before rollout

1. Snapshot account IDs, all BTC ledger balances, posting counts/checksums, V31 addresses, and transaction history before migration.
2. Create Bitcoin identity; verify mainnet address/script against public key and selected derivation path.
3. Reject wrong-network addresses, invalid checksums, duplicate active address, expired/replayed proof challenge, and mismatched key.
4. Atomically switch address; assert account UUID and exact ledger balance/posting history are unchanged and no duplicate balance row exists.
5. Assert V31 signature cannot spend Bitcoin UTXO and Bitcoin signature cannot spend V31 UTXO.
6. For on-chain mode, test actual owned Bitcoin Core UTXOs, fee cap, exact output, persisted raw transaction/TXID, idempotent broadcast, confirmations, restart, and reorg.
7. Reconcile external BTC against independent Bitcoin Mainnet evidence; do not infer it from the V31 reserve balance.

## Rollout

Read-only snapshot -> generate and verify new identities -> dry-run account/address mapping -> user-approved atomic address switch -> read-only external UTXO reconciliation -> separately approved on-chain movement where actual external UTXOs exist -> gradual rollout with rollback to legacy address for receive compatibility.

No migration is run against production by this specification. No balances, addresses, or transactions have been changed by this document.
