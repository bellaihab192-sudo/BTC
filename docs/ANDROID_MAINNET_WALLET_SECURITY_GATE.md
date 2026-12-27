# Android Mainnet Wallet — Security and Integration Gate

Status: implementation foundation only. This document does not claim an Android app or APK exists.

## Scope
Build a native Android application for the V31 Bitcoin Mainnet only. Do not add Testnet, candidate-network, or legacy network configuration. The Android client must use the exact address derivation, transaction serialization, signing preimage, and signature verification rules accepted by V31 consensus.

## Findings that block real signing
The current Go wallet implementation in `wallet.go` creates Ed25519 keys, serializes the private key into JSON in `Save(path)`, reloads it in `Load()`, exposes it through `Private()`, and signs transaction inputs through `core.SignInput`. The existing wallet test only covers save/load/address equality. This is not an acceptable mobile key-storage design.

Do not reuse plaintext JSON persistence in the Android app. Do not silently change the key format or address derivation: first pin the exact V31 test vectors and consensus verification behavior.

## Required Android architecture
- Native Kotlin app; no WebView wallet and no server-side signing.
- Separate modules: `wallet-core` (transaction/address compatibility), `keystore` (device key protection), `mainnet-api` (read-only node access), and UI.
- A signer interface must expose only public-key retrieval and signing of an explicitly reviewed transaction digest/preimage. UI and networking layers must never receive private-key bytes.
- Prefer a non-exportable Android Keystore Ed25519 key only on API/provider combinations where the platform demonstrably supports the exact algorithm and parameters. Verify support at runtime and with instrumentation tests; do not assume universal Ed25519 Keystore support.
- If platform Keystore cannot sign the required Ed25519 format, fail closed. Any alternative implementation requires an independently reviewed design for seed/key encryption, memory lifetime, backup exclusion, biometric/device-auth policy, and recovery.
- Never upload seed phrases, private keys, signing material, or decrypted key blobs to the node, API, analytics, crash reporting, or cloud backup.
- Disable Android Auto Backup for all wallet secrets and use explicit encrypted export/recovery flows only after the recovery format is specified.

## Verified V31 signing contract (source inspection)

The current consensus implementation is in `node/internal/core/types.go`:
- `NetworkID` is exactly `btc-mainnet-v10`; `AddressPrefix` is `btc`.
- `Address(pub)` is `btc` followed by the lowercase hex SHA-256 digest of the raw 32-byte Ed25519 public key.
- `Transaction.signingBytes(input)` copies the transaction, clears every input signature, clears public keys on all inputs except the one being signed, clears the transaction ID, and JSON-marshals the wrapper object `{"tx":...,"input":N}`.
- Go's JSON field names, struct field order, omission rules, integer formatting, and escaping are consensus compatibility requirements. The signed message is the complete JSON byte sequence, not a digest chosen by the mobile app.
- `SignInput` writes the raw Ed25519 public key and signature as lowercase hex, then refreshes the transaction ID using double SHA-256 of the transaction JSON with its ID field empty.

A deterministic vector is pinned in `node/internal/core/wallet_signing_vectors_test.go`:
- Seed bytes: `00 01 02 ... 1f` (test fixture only; never use this seed for funds).
- Public key: `03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8`.
- Address: `btc56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c`.
- Transaction: one input referencing txid `11` repeated 32 bytes, output index 1; one output of 123456789 base units to the derived address.
- Expected Ed25519 signature: `c7c187907c37b641f6989f3367ec8e3e7b3c7b6bc72cd84bcd0bddbdf8d6ee5b829f0ac8987ac0ddd589611a5e2ebdaea53ec0aebd99cc9510a9bf89306dd609`.
- Expected transaction ID after `SignInput`: `ad42dc26ab9753054e3cb4ede0cd17075ea17e165cc9f1ee699d1ef5d3d6b89c`.

This vector is a first interoperability fixture, not a substitute for broader multi-input, malformed-signature, altered-output, and Go-JSON-compatibility tests. The seed is public test data and must never be used to create a real wallet.

## V31 compatibility gates
Before implementing transaction broadcast, record and test:
1. Mainnet chain/network identifier and address prefix/checksum rules from V31 source.
2. Ed25519 public-key encoding and address derivation vectors.
3. Exact transaction signing preimage/digest and input-index semantics used by `core.SignInput`.
4. Consensus signature verification vectors, including invalid signatures and altered transaction fields.
5. Transaction serialization and fee/UTXO selection behavior.
6. Node API contract for balance, UTXOs, mempool state, transaction history, and broadcast.

No new derivation scheme, BIP path, mnemonic format, or signing preimage may be invented by the mobile client.

## Delivery phases
### Phase A — source-of-truth contract
Extract consensus-backed address/signature/transaction vectors from V31 and expose a stable, versioned wallet-core interface. Add cross-language golden tests. No signing or broadcast UI yet.

### Phase B — secure Android key boundary
Implement Android Keystore capability detection and a non-exportable signer where supported. Add instrumentation tests proving the private key is never serialized, logged, backed up, or sent over the network. Unsupported devices must show a clear unavailable state.

### Phase C — read-only wallet
Implement create/import only after the recovery format is defined; receive address, confirmed/unconfirmed balance, UTXO list, and transaction history against the Mainnet API. Verify TLS and server identity.

### Phase D — transaction review and signing
Build transaction previews from node-provided UTXOs, validate destination/amount/fee, require explicit user confirmation, sign locally, and verify the resulting signature locally against V31 vectors.

### Phase E — guarded broadcast
Keep broadcast disabled by default. Enable only after security review, cross-language consensus vectors, Android instrumentation tests, APK release signing, and live Mainnet dry-run/reconciliation checks all pass.

## Acceptance criteria
- CI builds a reproducible debug APK and a separately signed release APK.
- Unit and instrumentation tests pass on supported Android API levels and at least two device/provider configurations.
- No private key or seed appears in files, logs, backups, crash reports, HTTP requests, or analytics.
- Cross-language golden vectors match V31 exactly.
- Broadcast remains disabled unless an explicit release gate is approved.
- No claim of production readiness until the release APK is built, signed, inspected, and tested on a physical device.

## Android device-key implementation (in progress)

The Android app now has an explicit user-triggered device-key creation path backed by an Android Keystore Ed25519 key pair. The private key is never returned by the signer API; the app derives the V31 address from the raw 32-byte Ed25519 public key and exposes only public identity data. Signing accepts the exact preimage bytes supplied by the transaction layer and has a separate local verification method.

Important limitations:
- This path is device-bound, not a recovery phrase or portable backup. Uninstalling/resetting the device may make the key unrecoverable. The UI warns the user.
- Android Keystore Ed25519 availability and hardware-backed status vary by device/provider. Unsupported devices fail closed; hardware backing is not yet attested or claimed.
- The V31 serializer/transaction builder is not yet wired into this signer, and no send/broadcast action is exposed.
- The build JVM golden-vector test does not replace Android instrumentation tests against real Keystore providers.

## Instrumentation coverage

An Android instrumentation test now attempts Ed25519 key generation in the Android Keystore, signs the exact supplied byte array, verifies the signature, and confirms a modified preimage is rejected. If the Android provider does not support Ed25519, the test verifies that no fallback key alias is left behind. The CI workflow runs this test on an Android emulator.

Passing an emulator test is not hardware-backed-key attestation and does not replace testing on the user's physical phone. The app remains device-bound and has no recovery phrase export/import.

## Current state

The native Android Gradle project is present on Draft PR #89. The latest implementation also restores an already-created public wallet identity from Android Keystore when the app launches. The restore path checks for an existing alias and loads it without silently creating a replacement key. The receive address can be copied to the Android clipboard.

The Android instrumentation suite now covers:
- Ed25519 key generation/sign/verify using Android Keystore when the provider supports it.
- Rejection of a modified signing preimage.
- Unsupported-provider behavior without an exportable-key fallback or leftover alias.
- Loading an existing identity after creation, checking that the derived identity is unchanged, and verifying the signer's local verification path.

CI runs the JVM V31 address test, assembles a debug APK, and runs Android Keystore instrumentation on an emulator. Each latest-commit run must complete successfully before its result is treated as validation. Emulator success is not hardware-backed-key attestation and does not replace physical-device testing.

Still blocked / not implemented:
- A protocol-approved mnemonic, seed derivation, or portable recovery/import format.
- Physical-device compatibility and hardware-backed-key attestation.
- A production V31 transaction builder and transaction review/approval UI wired to the Keystore signer.
- Live balance, UTXO, and transaction-history synchronization against a deployed Mainnet node; the client implementation exists but is not yet live-verified.
- Signed release APK, independent security review, and Mainnet broadcast.

The Android Gradle project is present, but a successful APK build/artifact has not yet been verified for the latest commit. No APK is approved for installation as an official release or for storing funds. Broadcast remains disabled.


## Read-only Android Mainnet synchronization (PR #89 follow-up)

The Android client now has a read-only HTTPS repository for the existing V31 node endpoints:
- `GET /api/v1/network/identity` — validates the exact `btc-mainnet-v10` network identifier, requires `network_status=mainnet_active`, and requires a non-empty genesis hash. V31 reports `mainnet_active` only when its deterministic genesis matches and at least one peer is active and synchronized.
- `GET /api/v1/wallet/balance?address=...` — reads confirmed balance, projected balance, pending received/spent amounts, spendable balance, chain height, and the full address UTXO set.
- `GET /api/v1/wallet/history?address=...` — reads confirmed and local-mempool wallet history.

The app displays confirmed balance separately from the node's projected balance; unconfirmed net change is calculated as projected minus confirmed. It displays pending received and pending spent separately, lists up to eight UTXOs and history entries, and shows the node height. The API client only issues HTTP GET requests and has no signing, transaction submission, or broadcast method. The Android manifest declares Internet permission.

Security and operational limits:
- The app requires a clean HTTPS origin with a host; it rejects HTTP, malformed authorities, embedded credentials, query strings, and fragments.
- The identity endpoint must report the expected chain ID and active Mainnet status. Balance and history must both report the expected network ID and exactly the requested wallet address. A mismatch or failed request produces an error state, never a fabricated zero balance.
- The API currently reports the node's local mempool, not a globally complete view of every peer's mempool. Therefore unconfirmed figures are local-node observations, not a network-wide guarantee.
- The wallet history endpoint is sourced from the node's canonical chain plus its local mempool; it is not an external indexer.
- No live node URL has been configured or verified from this repository change. The user must supply the deployed Mainnet HTTPS endpoint to perform a live read.
- No transaction is signed, submitted, or broadcast by this read-only integration. Broadcast remains outside this client path.


## Legacy V31 wallet-file import contract (source verified)

The authoritative file format is implemented by `node/internal/wallet/wallet.go` in V31. `Wallet.Save(path)` writes an indented UTF-8 JSON object with exactly these persisted fields:
- `public_key`: lowercase hexadecimal Ed25519 public key (32 bytes / 64 hex characters).
- `private_key`: lowercase hexadecimal Ed25519 private key (64 bytes / 128 hex characters).
- `address`: V31 address derived by `core.Address(publicKey)`, equal to `btc` plus lowercase hex SHA-256 of the raw public key.

`Wallet.Load(path)` decodes `private_key`, requires exactly 64 bytes, derives the public key from the private key, and rejects the file unless the derived address equals `address`. The current Go test covers Save/Load/address equality only; it does not provide corruption, duplicate-field, oversized-file, or malicious-JSON coverage.

**Import security decision:** this legacy file contains the private key in plaintext. The Android app must never persist the imported JSON or private-key hex as-is, log it, copy it to clipboard, or upload it. Import must use Android's system document picker with a read-only content URI, enforce a small file-size limit, parse the three required fields strictly, decode exact key lengths, derive the public key from the private key, compare it to `public_key`, derive the V31 address, and compare it to `address` before accepting anything.

The existing Android Keystore Ed25519 key-generation API cannot simply adopt the private key from this file. Do not silently create a different wallet after import. A compatible import design must be separately implemented and reviewed: wrap the imported 64-byte Ed25519 private key using a fresh AES-256-GCM key generated and retained in Android Keystore, keep decrypted key bytes only for the shortest possible signing operation, and use an Ed25519 provider that is verified to produce byte-for-byte V31 signatures on the supported Android versions. If provider support, authenticated decryption, or vector parity is unavailable, reject import without altering the existing wallet. Exclude the encrypted blob and key metadata from Android backup unless a reviewed recovery design explicitly allows it.

Required import tests before enabling the UI:
1. Round-trip a generated V31 wallet fixture through the exact Go JSON format and Android parser.
2. Reject wrong private-key length, malformed hex, public/private mismatch, address mismatch, missing fields, duplicate JSON keys, oversized input, and malformed UTF-8/JSON.
3. Verify the imported public key and address against V31 vectors; prove no private material enters logs, HTTP requests, clipboard, backup, or plaintext persistent storage.
4. Verify Ed25519 signing against the existing Go consensus golden signature and transaction-ID vector on each supported Android provider.
5. Confirm a failed import never overwrites an existing device identity and leaves no partial key or plaintext temporary file.

Until these tests pass, the Android app must continue to state that legacy wallet-file import is unavailable. The file format is now identified, but import implementation and release approval are not implied by this documentation.
