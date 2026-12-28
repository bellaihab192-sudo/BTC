# Official Bitcoin Mainnet Wallet — Cross-Platform Requirements V1

## Product requirement
The official wallet is a cross-platform product, not an Android-only release. Supported targets:
- Android phones and tablets across supported Android API levels and CPU architectures.
- iPhone and iPad through a native iOS build distributed through TestFlight/App Store.
- A shared V31 protocol/cryptography implementation with platform-specific secure storage and user interfaces.

## Current repository status
The existing `android-wallet/` module is an Android-only implementation. It is not an iOS application and it is not the final official cross-platform product. Do not describe its APK as an iPhone-compatible build. No iOS target, Xcode project, signing profile, or App Store/TestFlight artifact is currently present in this branch.

## Required architecture before official release
1. **Protocol core:** one versioned, platform-independent V31 implementation with canonical address derivation, exact transaction preimage serialization, Ed25519 signing/verification, and golden vectors shared with the Go node. Do not fork consensus rules per UI platform.
2. **Platform adapters:** Android Keystore-backed AES-GCM wrapping; iOS Keychain/Secure Enclave only for capabilities actually supported by the chosen Ed25519 implementation. Do not claim Secure Enclave Ed25519 support unless verified on each supported Apple OS/device. The seed may be decrypted only for a bounded signing operation.
3. **Import compatibility:** import the same documented V31 wallet export on Android and iOS, validate the public key/address pair and private/public correspondence before persistence, never overwrite an existing wallet, and never log/export private material.
4. **Device coverage:** CI matrix for Android API/device architectures and iOS simulator/device builds; add physical-device validation on representative older and current devices. Define minimum supported OS versions from dependency and security support, not from a single test phone.
5. **Release:** separate Android APK/AAB and iOS signed archive/TestFlight pipeline; protect platform signing credentials; verify artifact signatures and publish checksums. An Android keystore does not sign iOS applications.
6. **Network safety:** read-only Mainnet balance/history first. Transaction construction and signing remain disabled in the UI until protocol vectors, recovery, threat review, and device tests pass. No transaction broadcast in this milestone.

## Acceptance criteria
- Same V31 import file yields identical public key and address on Android and iOS.
- Identical V31 signing preimage yields byte-for-byte identical Ed25519 signatures on both platforms and Go golden vectors.
- Encrypted-at-rest storage, tamper detection, safe import failure, and no-overwrite behavior are tested on both platforms.
- Android and iOS release artifacts are built and their signatures independently verified.
- Supported OS/device matrix and known limitations are documented before calling the wallet official.

## Explicit non-claims
Until the above work is implemented and tested, the project must not claim "works on all phones", "iPhone supported", "official release", or "signed release available".