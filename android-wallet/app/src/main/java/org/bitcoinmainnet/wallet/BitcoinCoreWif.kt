package org.bitcoinmainnet.wallet

import java.math.BigInteger
import java.security.MessageDigest

/**
 * Strict Bitcoin Core Mainnet WIF decoder/validator.
 * It validates import material only; it does not derive addresses or sign transactions.
 */
internal object BitcoinCoreWif {
    private const val ALPHABET = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
    private val CURVE_ORDER = BigInteger("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEBAAEDCE6AF48A03BBFD25E8CD0364141", 16)

    data class ImportedKeyMaterial(val privateKey: ByteArray, val compressed: Boolean) {
        fun clear() = privateKey.fill(0)
    }

    fun decodeMainnetWif(wif: String): ImportedKeyMaterial {
        require(wif.isNotBlank() && wif.length <= 60 && wif == wif.trim()) {
            "WIF is malformed"
        }
        val decoded = decodeBase58(wif)
        require(decoded.size == 37 || decoded.size == 38) { "WIF payload length is invalid" }
        val payload = decoded.copyOfRange(0, decoded.size - 4)
        val checksum = decoded.copyOfRange(decoded.size - 4, decoded.size)
        val expected = sha256(sha256(payload)).copyOfRange(0, 4)
        require(MessageDigest.isEqual(checksum, expected)) { "WIF checksum is invalid" }
        require((payload[0].toInt() and 0xff) == 0x80) { "Only Bitcoin Mainnet WIF is supported" }
        val compressed = payload.size == 34
        if (compressed) require(payload.last() == 0x01.toByte()) {
            "WIF compression marker is invalid"
        }
        val keyBytes = payload.copyOfRange(1, 33)
        val scalar = BigInteger(1, keyBytes)
        require(scalar.signum() > 0 && scalar < CURVE_ORDER) {
            keyBytes.fill(0)
            "WIF private key scalar is outside the secp256k1 range"
        }
        return ImportedKeyMaterial(keyBytes, compressed)
    }

    private fun decodeBase58(value: String): ByteArray {
        var number = BigInteger.ZERO
        for (char in value) {
            val digit = ALPHABET.indexOf(char)
            require(digit >= 0) { "WIF contains a character outside Base58" }
            number = number.multiply(BigInteger.valueOf(58)).add(BigInteger.valueOf(digit.toLong()))
        }
        val raw = number.toByteArray().let {
            if (it.isNotEmpty() && it[0] == 0.toByte()) it.copyOfRange(1, it.size) else it
        }
        val leadingZeroes = value.takeWhile { it == '1' }.length
        return ByteArray(leadingZeroes) + raw
    }

    private fun sha256(value: ByteArray): ByteArray =
        MessageDigest.getInstance("SHA-256").digest(value)
}
