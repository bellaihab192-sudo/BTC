package org.bitcoinmainnet.wallet

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class BitcoinCoreWifTest {
    @Test
    fun decodesCompressedMainnetWifAndAllowsClearingKeyBytes() {
        val imported = BitcoinCoreWif.decodeMainnetWif(
            "KwDiBf89QgGbjEhKnhXJuH7LrciVrZi3qYjgd9M7rFU73sVHnoWn"
        )
        assertTrue(imported.compressed)
        assertArrayEquals(ByteArray(31) + byteArrayOf(1), imported.privateKey)
        imported.clear()
        assertArrayEquals(ByteArray(32), imported.privateKey)
    }

    @Test
    fun decodesUncompressedMainnetWif() {
        val imported = BitcoinCoreWif.decodeMainnetWif(
            "5HpHagT65TZzG1PH3CSu63k8DbpvD8s5ip4nEB3kEsreAnchuDf"
        )
        assertFalse(imported.compressed)
        assertArrayEquals(ByteArray(31) + byteArrayOf(1), imported.privateKey)
        imported.clear()
    }

    @Test
    fun rejectsTestnetWifAndInvalidChecksum() {
        assertRejected("cMahea7zqjxrtgAbB7LSGbcQUr1uX1ojuat9jZodMN87JcbXMTcA")
        assertRejected("KwDiBf89QgGbjEhKnhXJuH7LrciVrZi3qYjgd9M7rFU73sVHnoWo")
    }

    @Test
    fun rejectsZeroScalarEvenWithValidChecksum() {
        assertRejected("KwDiBf89QgGbjEhKnhXJuH7LrciVrZi3qYjgd9M7rFU73Nd2Mcv1")
    }

    private fun assertRejected(value: String) {
        var rejected = false
        try { BitcoinCoreWif.decodeMainnetWif(value) }
        catch (_: IllegalArgumentException) { rejected = true }
        assertTrue("Expected WIF rejection", rejected)
    }
}
