package org.bitcoinmainnet.wallet

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class BitcoinCoreKeyDerivationTest {
    @Test
    fun derivesKnownCompressedMainnetPublicKeyAndP2pkhAddress() {
        val imported = BitcoinCoreWif.decodeMainnetWif(
            "KwDiBf89QgGbjEhKnhXJuH7LrciVrZi3qYjgd9M7rFU73sVHnoWn"
        )
        try {
            val derived = BitcoinCoreKeyDerivation.derive(imported)
            assertTrue(derived.compressed)
            assertEquals(
                "0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798",
                derived.publicKeyHex
            )
            assertEquals("1BgGZ9tcN4rm9KBzDn7KprQz87SZ26SAMH", derived.p2pkhAddress)
            assertNotNull(derived.p2wpkhAddress)
            assertTrue(derived.p2wpkhAddress!!.startsWith("bc1q"))
        } finally {
            imported.clear()
        }
    }

    @Test
    fun uncompressedWifDerivesLegacyAddressOnly() {
        val imported = BitcoinCoreWif.decodeMainnetWif(
            "5HpHagT65TZzG1PH3CSu63k8DbpvD8s5ip4nEB3kEsreAnchuDf"
        )
        try {
            val derived = BitcoinCoreKeyDerivation.derive(imported)
            assertFalse(derived.compressed)
            assertEquals(130, derived.publicKeyHex.length)
            assertEquals("1EHNa6Q4Jz2uvNExL497mE43ikXhwF6kZm", derived.p2pkhAddress)
            assertNull(derived.p2wpkhAddress)
        } finally {
            imported.clear()
        }
    }
}
