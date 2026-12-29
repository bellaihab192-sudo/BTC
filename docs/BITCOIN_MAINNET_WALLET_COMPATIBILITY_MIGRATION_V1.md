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


## 10. V31 source audit — 2026-12-29

The following are direct observations from the V31 `main` source, not deployment claims:

### Existing key and address implementation

- `node/internal/core/types.go` derives native addresses as `btc` + SHA-256(public Ed25519 key), and `SignInput` verifies Ed25519 signatures. This is the V31 identity domain; it is not a Bitcoin Core key/address implementation.
- `node/internal/wallet/wallet.go` creates Ed25519 keypairs and writes the private key as hex in a JSON file with mode 0600. That file format is not a Bitcoin Core wallet backup and is not suitable as an Android recovery format.
- The Android `MainActivity.kt` labels the network `btc-mainnet-v10`, creates/loads an Ed25519 Keystore identity, and explicitly states that transaction submission, broadcast, recovery export, and reviewed transaction signing are unavailable.
- The Android source tree currently exposes only `MainActivity.kt` under its wallet package. Its references to `AndroidKeystoreEd25519Signer` and `MainnetReadOnlyApi` do not resolve to files in that package on `main`. The expected Gradle build files at `android-wallet/app/build.gradle.kts`, `android-wallet/build.gradle.kts`, and `android-wallet/settings.gradle.kts` were not found. Therefore an official, reproducible Android build is not established by the current source tree.

### Existing Bitcoin Core signing path

- `node/internal/bitcoinrpc/core_wallet.go` contains a Bitcoin Core Mainnet PSBT signer. It checks the Core chain is `main`, refuses initial block download, checks the configured wallet is unlocked, creates/finalizes a PSBT, and verifies the finalized input set and exact destination amount. It returns signed bytes and deliberately does not broadcast.
- `node/cmd/node/main.go` exposes `POST /api/v1/bitcoin/mainnet/withdrawals/sign`, protected by `X-Bitcoin-Signer-Token` and the `BITCOIN_MAINNET_SIGNER_API_TOKEN` environment variable (minimum 32 characters). It pins the change address to `BITCOIN_CORE_CHANGE_ADDRESS`.
- `node/internal/withdrawal/intents.go` still persists every request with status `blocked_adapter_unavailable` and `execution_enabled=false`; it explicitly does not reserve funds, sign, or broadcast.
- `node/internal/withdrawal/registry.go` sets Bitcoin Mainnet `ExecutionEnabled=false`. The HTTP withdrawal registry also reports `execution_enabled=false`.
- `POST /api/v1/bitcoin/mainnet/broadcast` is separately gated by `BITCOIN_MAINNET_BROADCAST_ENABLED`; it broadcasts raw signed transaction bytes through the configured Bitcoin RPC endpoint. This is not wired into the withdrawal intent lifecycle.

### Blocking integration and safety gaps before any Mainnet send

1. No durable database-backed treasury UTXO reservation is connected to `CreateIntent` or the PSBT signer. The signer accepts caller-supplied outpoints but does not itself query `gettxout` to prove each outpoint remains unspent/confirmed or reconcile it with a durable reservation record before signing.
2. The signer validates the exact recipient amount and forbids non-change outputs, but a production approval record must also bind the request ID, reserved outpoints, destination, amount, fee ceiling, change policy, expiry, and one-time authorization. The current signer request has no withdrawal-intent ID or approval nonce.
3. The signing endpoint and broadcast endpoint are separate APIs; no worker state machine is present in these inspected files to persist the signed raw transaction and txid, broadcast idempotently, then track confirmations/replacements/reorgs.
4. The Android source presently has no Bitcoin secp256k1/BIP-39/BIP-32 signing or restore implementation, no transaction submission flow, and no complete Gradle project definition in the expected paths.
5. The external reserve wallet's actual Bitcoin Mainnet UTXOs, ownership, confirmations, spendable amount, and change address have not been proven by this source audit. The stated 5,000,000 BTC reserve must remain an unverified claim until reconciled to live Bitcoin Mainnet UTXOs controlled by the configured treasury wallet.

**Disposition:** keep this PR draft and keep withdrawal execution disabled. Do not enable either broadcast or withdrawal flags, do not migrate or relabel V31 balances, and do not issue a wallet APK until the gaps above are implemented and tested. This audit does not claim that any transaction has been signed or broadcast.


### 11. Incremental signer hardening — confirmed UTXO preflight

On the compatibility branch, `node/internal/bitcoinrpc/core_wallet.go` now queries Bitcoin Core `gettxout(txid, vout, false)` for every requested reserve outpoint before creating a PSBT. It refuses missing/spent outputs, outputs without at least one confirmation, invalid/non-positive values, integer overflow, and a confirmed-input total that does not cover the approved recipient amount plus the maximum fee. Passing `false` for `include_mempool` excludes mempool-only outputs from this preflight.

The signer test fixture now asserts that `gettxout` is called before PSBT creation. This is a source-level hardening change only; it does **not** replace a durable database reservation or prove that two concurrent withdrawal workers cannot race for the same UTXO. A database-backed unique reservation/lease with atomic state transition is still mandatory, and CI/test execution has not been claimed here.


### 12. BTC1 database migration cross-check

The current `bellaihab192-sudo/BTC1` `main` branch already includes migrations 026–034 in `db/postgresql_setup.sql`; a second competing reservation schema must not be invented.

- Migration 014 defines reserve addresses, reserve UTXOs, proof/confirmation status, and the verified-unspent balance view.
- Migrations 026–033 define atomic user-ledger holds, unique active UTXO reservations, six-confirmation maturity enforcement, durable signing/broadcast queues, and signed-TX persistence primitives.
- Migration 034 defines the official reserve as `single_non_additive` and deliberately leaves `external_reserve_address_id` unset until the external Bitcoin address and control are verified. Its reconciliation view therefore cannot currently report a reconciled external reserve merely from the internal V31 reserve balance.
- The BTC1 setup file includes these migrations, but the GitHub source search found no matching implementation references to `BITCOIN_MAINNET_SIGNER_API_TOKEN`, the V31 `/api/v1/bitcoin/mainnet/withdrawals/sign` endpoint, or the SQL worker claim functions. This indicates that database primitives exist in source but their end-to-end worker wiring is not established by this inspection.

**Implementation consequence:** reuse and integrate the existing BTC1 migrations 014 and 026–034; do not create another reservation migration or run these migrations against production as part of this source-only change. The next integration must bind each SQL reservation row to the exact signer request and make worker lease ownership, approval, reserved outpoints, destination, amount, fee cap, signed raw transaction, and locally derived TXID verifiable end to end.


### 13. Treasury wallet ownership checks

The signer preflight now additionally requires Bitcoin Core wallet ownership of each selected input address via wallet-scoped `getaddressinfo`, and requires the configured change address to pass wallet-scoped `validateaddress` with both `isvalid` and `ismine` true. This is a fail-closed check: if Core cannot map a selected UTXO script to one unambiguous address, signing is refused. Tests' RPC fixture now models these ownership checks and verifies they occur before PSBT creation.

This still is not a durable UTXO lock. There remains a race between preflight and PSBT creation unless the production worker claims the exact outpoints in BTC1's existing unique reservation table and passes a signed, one-time approval binding to the signer. CI has not run for the latest commits (no workflow run was returned by GitHub for the head SHA); do not treat source changes as passing tests.
