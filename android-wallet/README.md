# Bitcoin Mainnet Android wallet — read-only milestone

This is a native Kotlin/Jetpack Compose Android client for the V31 network identity and existing read-only wallet APIs.

## Current functionality
- HTTPS node URL entry (cleartext HTTP is rejected by the app).
- Mainnet identity check: requires `btc-mainnet-v10` and address prefix `btc`.
- Reads and displays confirmed, spendable, projected, pending-received and pending-spent balances from `/api/v1/wallet/balance`.
- Reads recent activity from `/api/v1/wallet/history`.
- Uses the node's existing eight-decimal base-unit convention.

## V31 cryptographic compatibility (verification only)
- `V31WalletCompatibility` derives the V31 address as `btc` plus lowercase hex SHA-256 of the raw 32-byte Ed25519 public key.
- It verifies the pinned V31 Ed25519 golden signature against the exact Go JSON signing preimage in an Android instrumentation test, and rejects modified messages and malformed key/signature lengths.
- Verification depends on an Android security provider exposing Ed25519 through JCA. Unsupported providers fail closed; this helper does not generate keys or sign.
- The Go-side `V31 wallet signing vectors` CI workflow has passed for the preceding source revision; the Android instrumentation run for this new compatibility test is pending.

## Deliberate safety limits
This milestone does not create/import keys, store seed phrases, sign, construct, submit, or broadcast transactions. It does not expose send/swap/trading controls. Never enter a seed phrase or private key. No key material is sent to the node.

The node API currently returns the balance UTXO set and mempool-derived pending values. The app renders aggregate balance fields and transaction identifiers; pending receipts remain separate from confirmed funds, and spendable balance excludes reserved inputs and immature coinbase outputs.

## Build
From this directory with JDK 17 and Gradle 8.9:
`gradle assembleDebug`

Output:
`app/build/outputs/apk/debug/app-debug.apk`

The GitHub Actions workflow builds this debug artifact. A debug APK is not a production release. A release requires a separately controlled signing key, reproducible release build, device tests, and a later secure signer implementation.
