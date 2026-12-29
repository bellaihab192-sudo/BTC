# Bitcoin Mainnet Wallet Compatibility and Identity Migration V1

Status: implementation specification; no wallet funds or keys are changed by this document.
Scope: V31 Mainnet wallet identity plus an explicitly separate Bitcoin Core Mainnet signing identity.
Source of truth: the V31 `main` branch. Do not import candidate, V29, testnet, or pre-launch genesis behavior.

## 1. Non-negotiable invariants

1. Existing V31 account IDs, public keys, addresses, balances, transaction history, and signatures remain immutable.
2. A V31 address beginning with `btc` is a V31 address. It is not a Bitcoin Core address and must never be relabeled as one.
3. Bitcoin Core Mainnet uses Bitcoin's secp256k1 key model and standard Mainnet scripts/addresses (Base58Check P2PKH/P2SH and Bech32/Bech32m witness addresses).
4. An account may link a second Bitcoin Core wallet identity only after proving control of that key using a server challenge and a signature verified against the derived public key/address.
5. Linking identities does not move coins, mint coins, convert V31 balances, or create external UTXOs.
6. Internal reserve accounting and external Bitcoin reserve UTXOs are one backing pool for reconciliation; never add the same reserve twice.
7. No withdrawal is signable/broadcastable unless the selected inputs are verified unspent on Bitcoin Mainnet, reserved atomically, and controlled by the configured treasury signer.

## 2. Identity model

Use a stable internal account UUID as the parent identity. Store each network identity as a child record:

- `account_id`
- `network_id` (`v31-mainnet` or `bitcoin-mainnet`)
- `address`
- `public_key` (public material only)
- `key_origin` / derivation metadata where applicable
- `proof_verified_at`
- `status` (`active`, `superseded`, `revoked`)
- timestamps and audit metadata

Enforce unique active (network_id, address) and unique account/network identity constraints as appropriate. Never store plaintext private keys, WIF, seed phrases, or PSBT signing secrets in the application database.

## 3. Wallet creation and restore

- New V31 wallets continue using the existing V31 key scheme; do not silently replace it.
- A Bitcoin Core wallet is created/imported as a separate key domain using a reviewed BIP-39/BIP-32/BIP-44/49/84/86 implementation with explicit Mainnet derivation paths. Do not invent a derivation path or claim compatibility from WIF decoding alone.
- Restore must derive candidate addresses locally, then compare against server-side account identity records and independently queried chain history.
- Imported WIF is legacy single-key import only; validate network prefix/checksum/scalar and immediately move key material into platform-backed secure storage. Never log or transmit it.
- Android private keys remain device-side, protected by Android Keystore where supported; signing should use a vetted secp256k1 implementation and explicit script/sighash handling.

## 4. Proof-of-control linking flow

1. Authenticated account requests a one-time, expiring, single-use challenge scoped to `bitcoin-mainnet` and the exact address.
2. Client signs the domain-separated challenge locally using the corresponding key.
3. Server validates message, expiry, nonce consumption, address encoding, public-key-to-address relation, and signature for the claimed script type.
4. Server inserts the linked identity in one transaction and writes an immutable audit event.
5. Replays, mismatched network prefixes, malformed scripts, and duplicate active links fail closed.

A V31 Ed25519 login signature is never accepted as proof of a Bitcoin Core secp256k1 key.

## 5. Balance and history presentation

- Show V31 balance and Bitcoin Core Mainnet balance as separate network balances under one account.
- Preserve the original V31 balance rows and transaction identifiers.
- Bitcoin Core balance is derived from independently verified chain data (node/wallet indexer), with explicit confirmed, unconfirmed, reserved, and spendable amounts.
- Do not copy a V31 balance into the Bitcoin Core balance column.
- Do not infer Bitcoin ownership from a V31 address or from a user-supplied reserve claim.

## 6. Withdrawal safety contract

The withdrawal API must:
- create an idempotent durable request before attempting signing;
- validate a Bitcoin Mainnet destination and integer satoshi amount;
- obtain fee/weight estimates from the configured Bitcoin Core Mainnet node;
- select only verified treasury UTXOs and atomically reserve every outpoint;
- enforce coinbase maturity, confirmations, dust, fee ceilings, change policy, and exact output set;
- request PSBT signing from the isolated V31 treasury signing service only if that service explicitly supports Bitcoin Core transaction signing; otherwise use a dedicated Bitcoin secp256k1 signer;
- verify the finalized transaction against the approved PSBT and expected outputs before broadcast;
- persist raw transaction and txid before broadcast; make broadcast idempotent;
- release reservations only on safe cancellation/expiry or a verified terminal failure;
- reconcile confirmations, replacements, and reorgs.

A V31 Ed25519 signature is not a Bitcoin transaction signature. A signer must not be described as supporting Bitcoin Core until it constructs and verifies the exact Bitcoin sighash and script witness.

## 7. Migration rollout

Phase A — Read-only inventory:
- export counts and checksums of existing V31 accounts, wallet addresses, balance rows, and transaction history;
- identify all existing key schemes and Android restore formats;
- snapshot database and verify restore procedure.

Phase B — Additive schema:
- add linked-identity tables and audit events in a new forward-only migration;
- no updates/deletes to existing balance or transaction rows;
- backfill only stable account references, not external addresses or external balances.

Phase C — Proof-of-control:
- ship linking and local key management behind disabled feature flags;
- test replay, expiry, duplicate address, wrong-network, malformed signature, and device restore.

Phase D — Read-only Bitcoin Core sync:
- reconcile addresses and UTXOs against Bitcoin Core Mainnet;
- compare node results with an independent source;
- no signing or broadcast.

Phase E — Controlled withdrawal:
- enable only after treasury ownership, UTXO reservation, PSBT signing, output verification, broadcast, confirmation, and reorg tests pass on production Mainnet with explicit operator approval.

## 8. Required acceptance tests

- V31 wallet restore yields the same V31 address and unchanged account balance.
- Linking a Bitcoin Core identity does not change V31 balances or transaction history.
- Bitcoin Core restore derives the same address set for each supported derivation path.
- Wrong-network WIF/address and invalid checksum are rejected.
- Challenge replay and expired challenge are rejected.
- A V31 Ed25519 signature cannot pass Bitcoin Core proof-of-control or transaction verification.
- UTXO reservations are atomic under concurrent withdrawal requests.
- A transaction with altered recipient, amount, fee, change, or script is rejected before broadcast.
- Restart/retry does not double-broadcast or release a live reservation.
- Reorg handling restores correct reservation and confirmation state.

## 9. Explicit non-goals

This change does not alter V31 consensus, genesis, supply, balances, or existing addresses; does not bridge or wrap assets; does not convert internal credits into external BTC; and does not enable a withdrawal merely because a feature flag is true.
