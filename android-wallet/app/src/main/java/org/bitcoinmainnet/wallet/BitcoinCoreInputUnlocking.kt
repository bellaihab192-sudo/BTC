package org.bitcoinmainnet.wallet

import org.bouncycastle.crypto.digests.RIPEMD160Digest
import java.security.MessageDigest

/**
 * Creates unlocking data for standard single-key P2PKH and native P2WPKH inputs.
 * The supplied digest must already be computed using the matching sighash
 * algorithm. This class never chooses UTXOs or broadcasts transactions.
 */
internal object BitcoinCoreInputUnlocking {
    data class UnlockingData(val scriptSig: ByteArray, val witness: List<ByteArray>)

    fun signP2pkh(
        imported: BitcoinCoreWif.ImportedKeyMaterial,
        digest32: ByteArray,
        expectedScriptPubKey: ByteArray
    ): UnlockingData {
        require(expectedScriptPubKey.size == 25 &&
            expectedScriptPubKey.copyOfRange(0, 3).contentEquals(byteArrayOf(0x76, 0xa9.toByte(), 0x14)) &&
            expectedScriptPubKey.copyOfRange(23, 25).contentEquals(byteArrayOf(0x88.toByte(), 0xac.toByte()))) {
            "Expected a standard P2PKH scriptPubKey"
        }
        val publicKey = BitcoinCoreKeyDerivation.derive(imported)
        val publicKeyBytes = hex(publicKey.publicKeyHex)
        require(hash160(publicKeyBytes).contentEquals(expectedScriptPubKey.copyOfRange(3, 23))) {
            "Imported key does not control this P2PKH output"
        }
        val der = BitcoinCoreEcdsaSigner.signDigest(imported, digest32)
        require(BitcoinCoreEcdsaSigner.verifyDigest(publicKeyBytes, digest32, der)) {
            "Locally generated P2PKH signature failed verification"
        }
        val signatureWithHashType = der + byteArrayOf(0x01)
        val scriptSig = pushData(signatureWithHashType) + pushData(publicKeyBytes)
        return UnlockingData(scriptSig, emptyList())
    }

    fun signP2wpkh(
        imported: BitcoinCoreWif.ImportedKeyMaterial,
        digest32: ByteArray,
        expectedScriptPubKey: ByteArray
    ): UnlockingData {
        require(imported.compressed) { "Native P2WPKH requires a compressed public key" }
        require(expectedScriptPubKey.size == 22 &&
            expectedScriptPubKey[0] == 0.toByte() &&
            expectedScriptPubKey[1] == 20.toByte()) {
            "Expected a native P2WPKH scriptPubKey"
        }
        val publicKey = BitcoinCoreKeyDerivation.derive(imported)
        val publicKeyBytes = hex(publicKey.publicKeyHex)
        require(hash160(publicKeyBytes).contentEquals(expectedScriptPubKey.copyOfRange(2, 22))) {
            "Imported key does not control this P2WPKH output"
        }
        val der = BitcoinCoreEcdsaSigner.signDigest(imported, digest32)
        require(BitcoinCoreEcdsaSigner.verifyDigest(publicKeyBytes, digest32, der)) {
            "Locally generated P2WPKH signature failed verification"
        }
        val signatureWithHashType = der + byteArrayOf(0x01)
        val scriptSig = ByteArray(0)
        return UnlockingData(scriptSig, listOf(signatureWithHashType, publicKeyBytes))
    }

    private fun pushData(value: ByteArray): ByteArray {
        require(value.size <= 75) { "Only minimal direct data pushes up to 75 bytes are supported" }
        return byteArrayOf(value.size.toByte()) + value
    }

    private fun hash160(value: ByteArray): ByteArray {
        val sha = MessageDigest.getInstance("SHA-256").digest(value)
        val digest = RIPEMD160Digest()
        digest.update(sha, 0, sha.size)
        return ByteArray(digest.digestSize).also { digest.doFinal(it, 0) }
    }

    private fun hex(value: String): ByteArray =
        ByteArray(value.length / 2) { index ->
            value.substring(index * 2, index * 2 + 2).toInt(16).toByte()
        }
}
