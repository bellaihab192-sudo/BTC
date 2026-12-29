# V31 Bitcoin Mainnet iOS wallet core — foundation

This Swift Package is the initial iOS-specific foundation for the official V31 Mainnet wallet. It is **not** an iPhone app, signed IPA, or TestFlight build.

## Implemented
- V31 network identifier and public address derivation (btc + lowercase SHA-256 of the raw 32-byte Ed25519 public key).
- Ed25519 public-key derivation and signature verification through Apple's CryptoKit.
- Device-only Keychain storage for a single wallet seed, with no-overwrite behavior.
- Import of the documented plaintext legacy JSON format, validating seed/public-key/address consistency before persistence.
- Deterministic identity tests matching the Go V31 public golden vector and Keychain/import behavior tests.

## Not implemented
- Secure Enclave Ed25519 key storage; Keychain accessibility is used, and hardware isolation is not claimed.
- Encrypted website backup import (PBKDF2-SHA256 + AES-256-GCM).
- Duplicate-key-resistant strict JSON parser for hostile import files.
- V31 transaction JSON serialization/signing preimage compatibility. Transaction signing remains deliberately unavailable through the Keychain adapter.
- Balance/history networking, wallet UI, transaction submission, or broadcast.
- Xcode app target, provisioning, Apple signing, or TestFlight distribution.

## Security boundary
Never use the public test seed in production. Do not persist or log seed material. Keychain items use WhenUnlockedThisDeviceOnly and are not synced. Seed bytes are cleared from mutable buffers on exit, but Swift/runtime copies cannot be guaranteed to be physically erased. No transaction signing or broadcast is enabled. The app must not be called production-ready until Go's exact JSON signing preimage and signature vector are reproduced byte-for-byte, import parsing is hardened, and device/security review passes.

## Build and test
On macOS with Xcode command-line tools, run `swift test` from this directory. A macOS runner must complete the repository CI before this package is treated as continuously verified.
