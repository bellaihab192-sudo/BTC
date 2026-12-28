# V31 Bitcoin Mainnet iOS wallet core — foundation

This Swift Package is the first iOS-specific foundation for the official V31 Mainnet wallet. It is **not** an iPhone app, signed IPA, or TestFlight build.

## Implemented
- V31 network identifier and public address derivation (btc + lowercase SHA-256 of the raw 32-byte Ed25519 public key).
- Ed25519 public-key derivation, signing, and verification through Apple's CryptoKit.
- A deterministic identity test matching the Go V31 public golden vector.

## Not implemented
- Keychain/Secure Enclave persistence or recovery.
- Importing the Android/legacy JSON wallet format.
- Transaction serialization/preimage construction.
- Balance/history networking, UI, transaction submission, or broadcast.
- Xcode app target, provisioning, Apple signing, or TestFlight distribution.

## Security boundary
Never use the public test seed in production. Do not persist or log seed material. No key persistence or transaction broadcast is exposed by this package. Before signing V31 transactions, implement byte-for-byte Go JSON serialization and verify the exact consensus signing vector, not merely generic Ed25519 round trips.

## Build and test
On macOS with Xcode command-line tools, run: swift test (from this directory).
A macOS runner must be added to repository CI before this package is continuously verified.
