package org.bitcoinmainnet.wallet

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class BitcoinCoreEcdsaSignerTest {
    @Test
    fun signsDeterministicallyAndVerifiesLowSBitcoinSignature() {
        val imported = BitcoinCoreWif.decodeMainnetWif(
            "KwDiBf89QgGbjEhKnhXJuH7LrciVrZi3qYjgd9M7rFU73sVHnoWn"
        )
        try {
            val key = BitcoinCoreKeyDerivation.derive(imported)
            val publicKey = key.publicKeyHex.chunked(2).map { it.toInt(16).toByte() }.toByteArray()
            val digest = ByteArray(32) { it.toByte() }

            val first = BitcoinCoreEcdsaSigner.signDigest(imported, digest)
            val second = BitcoinCoreEcdsaSigner.signDigest(imported, digest)

            assertArrayEquals(first, second)
            assertTrue(BitcoinCoreEcdsaSigner.verifyDigest(publicKey, digest, first))
            assertFalse(BitcoinCoreEcdsaSigner.verifyDigest(publicKey, ByteArray(32) { 7 }, first))
        } finally {
            imported.clear()
        }
    }

    @Test
    fun rejectsNon32ByteDigest() {
        val imported = BitcoinCoreWif.decodeMainnetWif(
            "KwDiBf89QgGbjEhKnhXJuH7LrciVrZi3qYjgd9M7rFU73sVHnoWn"
        )
        try {
            var rejected = false
            try {
                BitcoinCoreEcdsaSigner.signDigest(imported, ByteArray(31))
            } catch (_: IllegalArgumentException) {
                rejected = true
            }
            assertTrue(rejected)
        } finally {
            imported.clear()
        }
    }
}
