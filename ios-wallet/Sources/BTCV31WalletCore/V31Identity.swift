import CryptoKit
import Foundation

/// Public V31 Mainnet identity helpers. No recovery, persistence, transaction
/// construction, or network broadcast is implemented in this package.
public enum V31Identity {
    public static let networkID = "btc-mainnet-v10"
    public static let addressPrefix = "btc"

    public static func address(publicKey: Data) throws -> String {
        guard publicKey.count == 32 else { throw V31IdentityError.invalidPublicKeyLength }
        let digest = SHA256.hash(data: publicKey)
        return addressPrefix + Data(digest).map { String(format: "%02x", $0) }.joined()
    }

    /// Derives an Ed25519 public key from an exact 32-byte V31 seed.
    /// Callers must never persist or log the supplied seed.
    public static func publicKey(seed: Data) throws -> Data {
        guard seed.count == 32 else { throw V31IdentityError.invalidSeedLength }
        return Curve25519.Signing.PrivateKey(rawRepresentation: seed).publicKey.rawRepresentation
    }

    public static func sign(message: Data, seed: Data) throws -> Data {
        guard seed.count == 32 else { throw V31IdentityError.invalidSeedLength }
        return try Curve25519.Signing.PrivateKey(rawRepresentation: seed).signature(for: message)
    }

    public static func verify(signature: Data, message: Data, publicKey: Data) -> Bool {
        guard publicKey.count == 32 else { return false }
        do {
            let key = try Curve25519.Signing.PublicKey(rawRepresentation: publicKey)
            return key.isValidSignature(signature, for: message)
        } catch { return false }
    }
}

public enum V31IdentityError: Error, Equatable {
    case invalidSeedLength
    case invalidPublicKeyLength
}
