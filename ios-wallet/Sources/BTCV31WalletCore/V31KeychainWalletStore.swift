import CryptoKit
import Foundation
import Security

/// Stores only the 32-byte Ed25519 seed as a Keychain generic-password item.
/// This uses device-only Keychain accessibility; it does not claim Secure Enclave
/// protection for Ed25519 private keys.
public final class V31KeychainWalletStore {
    public struct Identity: Equatable {
        public let publicKeyHex: String
        public let address: String
    }

    private let service: String

    public init(service: String = "org.bitcoinmainnet.wallet.v31") {
        self.service = service
    }

    /// Creates a new random V31 wallet. Existing Keychain items are never replaced.
    public func createWallet() throws -> Identity {
        var seed = Data(count: 32)
        let status = seed.withUnsafeMutableBytes { buffer in
            SecRandomCopyBytes(kSecRandomDefault, 32, buffer.baseAddress!)
        }
        guard status == errSecSuccess else { throw V31KeychainError.randomGenerationFailed }
        defer { seed.resetBytes(in: 0..<seed.count) }
        return try store(seed: seed)
    }

    /// Imports the documented legacy JSON export with public_key, private_key
    /// (seed||public-key, hex), and address fields. Encrypted website backups
    /// are intentionally not accepted by this first iOS increment.
    public func importLegacyJSON(_ data: Data) throws -> Identity {
        guard !data.isEmpty, data.count <= 16 * 1024 else {
            throw V31KeychainError.invalidWalletFile
        }
        let object = try JSONSerialization.jsonObject(with: data, options: [.fragmentsAllowed])
        guard let fields = object as? [String: Any],
              Set(fields.keys) == Set(["public_key", "private_key", "address"]),
              let publicHex = fields["public_key"] as? String,
              let privateHex = fields["private_key"] as? String,
              let address = fields["address"] as? String,
              let publicKey = Self.decodeHex(publicHex, expectedBytes: 32),
              let privateKey = Self.decodeHex(privateHex, expectedBytes: 64) else {
            throw V31KeychainError.invalidWalletFile
        }

        var seed = Data(privateKey.prefix(32))
        defer { seed.resetBytes(in: 0..<seed.count) }
        let embeddedPublic = Data(privateKey.suffix(32))
        let derivedPublic = try V31Identity.publicKey(seed: seed)
        guard publicKey == embeddedPublic,
              publicKey == derivedPublic,
              try V31Identity.address(publicKey: publicKey) == address else {
            throw V31KeychainError.identityMismatch
        }
        return try store(seed: seed)
    }

    public func loadIdentity() throws -> Identity {
        let seed = try loadSeed()
        var mutableSeed = seed
        defer { mutableSeed.resetBytes(in: 0..<mutableSeed.count) }
        let publicKey = try V31Identity.publicKey(seed: mutableSeed)
        return Identity(
            publicKeyHex: Self.hex(publicKey),
            address: try V31Identity.address(publicKey: publicKey)
        )
    }

    public func sign(message: Data) throws -> Data {
        var seed = try loadSeed()
        defer { seed.resetBytes(in: 0..<seed.count) }
        return try V31Identity.sign(message: message, seed: seed)
    }

    private func store(seed: Data) throws -> Identity {
        let publicKey = try V31Identity.publicKey(seed: seed)
        let address = try V31Identity.address(publicKey: publicKey)
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: "primary-wallet",
            kSecAttrAccessible as String: kSecAttrAccessibleWhenUnlockedThisDeviceOnly,
            kSecValueData as String: seed
        ]
        let status = SecItemAdd(query as CFDictionary, nil)
        guard status == errSecSuccess else {
            if status == errSecDuplicateItem { throw V31KeychainError.walletAlreadyExists }
            throw V31KeychainError.keychainFailure(status)
        }
        return Identity(publicKeyHex: Self.hex(publicKey), address: address)
    }

    private func loadSeed() throws -> Data {
        // A fixed account identifier enforces one wallet per store and prevents overwrite.
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: "primary-wallet",
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne
        ]
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        guard status == errSecSuccess, let seed = result as? Data, seed.count == 32 else {
            throw V31KeychainError.walletNotFound
        }
        return seed
    }

    private static func decodeHex(_ value: String, expectedBytes: Int) -> Data? {
        guard value.count == expectedBytes * 2,
              value.range(of: "^[0-9a-fA-F]+$", options: .regularExpression) != nil else { return nil }
        var bytes = Data()
        var index = value.startIndex
        while index < value.endIndex {
            let next = value.index(index, offsetBy: 2)
            guard let byte = UInt8(value[index..<next], radix: 16) else { return nil }
            bytes.append(byte)
            index = next
        }
        return bytes
    }

    private static func hex(_ data: Data) -> String {
        data.map { String(format: "%02x", $0) }.joined()
    }
}

public enum V31KeychainError: Error, Equatable {
    case randomGenerationFailed
    case invalidWalletFile
    case identityMismatch
    case walletAlreadyExists
    case walletNotFound
    case keychainFailure(OSStatus)
}
