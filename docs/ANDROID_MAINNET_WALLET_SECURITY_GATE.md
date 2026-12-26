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

## Current state
This branch adds the implementation/security contract only. The repository currently has Go wallet code and web wallet pages; an Android Gradle project and verified APK have not yet been established.