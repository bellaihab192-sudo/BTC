import XCTest
@testable import BTCV31WalletCore

final class V31IdentityTests: XCTestCase {
    func testV31GoGoldenIdentityVector() throws {
        // Public deterministic fixture from the Go V31 signing-vector test.
        // This seed is test-only and must never be used for funds.
        let seed = Data((0..<32).map(UInt8.init))
        let publicKey = try V31Identity.publicKey(seed: seed)
        XCTAssertEqual(
            publicKey.map { String(format: "%02x", $0) }.joined(),
            "03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8"
        )
        XCTAssertEqual(
            try V31Identity.address(publicKey: publicKey),
            "btc56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c"
        )
    }

    func testRejectsWrongSeedAndPublicKeyLengths() {
        XCTAssertThrowsError(try V31Identity.publicKey(seed: Data([0x01])))
        XCTAssertThrowsError(try V31Identity.address(publicKey: Data([0x01])))
    }

    func testEd25519SignatureRoundTrip() throws {
        let seed = Data((0..<32).map(UInt8.init))
        let publicKey = try V31Identity.publicKey(seed: seed)
        let message = Data("V31 iOS signing compatibility".utf8)
        let signature = try V31Identity.sign(message: message, seed: seed)
        XCTAssertTrue(V31Identity.verify(signature: signature, message: message, publicKey: publicKey))
        XCTAssertFalse(V31Identity.verify(signature: signature, message: Data("tampered".utf8), publicKey: publicKey))
    }
    func testKeychainWalletCreationAndNoOverwrite() throws {
        let store = V31KeychainWalletStore(service: "org.bitcoinmainnet.tests.\(UUID().uuidString)")
        let created = try store.createWallet()
        XCTAssertEqual(try store.loadIdentity(), created)
        let message = Data("local signing check".utf8)
        let signature = try store.sign(message: message)
        let publicKey = Data(stride(from: 0, to: created.publicKeyHex.count, by: 2).map { index in
            let start = created.publicKeyHex.index(created.publicKeyHex.startIndex, offsetBy: index)
            let end = created.publicKeyHex.index(start, offsetBy: 2)
            return UInt8(created.publicKeyHex[start..<end], radix: 16)!
        })
        XCTAssertTrue(V31Identity.verify(signature: signature, message: message, publicKey: publicKey))
        XCTAssertThrowsError(try store.createWallet())
    }

    func testImportsLegacyV31JSONAndRejectsOverwrite() throws {
        let seed = Data((0..<32).map(UInt8.init))
        let publicKey = try V31Identity.publicKey(seed: seed)
        let address = try V31Identity.address(publicKey: publicKey)
        let privateKey = seed + publicKey
        let hex = { (data: Data) in data.map { String(format: "%02x", $0) }.joined() }
        let json = try JSONSerialization.data(withJSONObject: [
            "public_key": hex(publicKey),
            "private_key": hex(privateKey),
            "address": address
        ])
        let store = V31KeychainWalletStore(service: "org.bitcoinmainnet.import-tests.\(UUID().uuidString)")
        let imported = try store.importLegacyJSON(json)
        XCTAssertEqual(imported.address, address)
        XCTAssertThrowsError(try store.importLegacyJSON(json))
    }

}
