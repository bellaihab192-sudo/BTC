package org.bitcoinmainnet.wallet

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class BitcoinCoreInputUnlockingTest {
    private val wif = "KwDiBf89QgGbjEhKnhXJuH7LrciVrZi3qYjgd9M7rFU73sVHnoWn"

    @Test
    fun buildsP2pkhScriptSigWithDerSignatureAndSighashAllByte() {
        val imported = BitcoinCoreWif.decodeMainnetWif(wif)
        try {
            val publicKey = BitcoinCoreKeyDerivation.derive(imported)
            val hash = hash160(hex(publicKey.publicKeyHex))
            val scriptPubKey = hex("76a914") + hash + hex("88ac")
            val digest = ByteArray(32) { it.toByte() }
            val unlocking = BitcoinCoreInputUnlocking.signP2pkh(imported, digest, scriptPubKey)

            assertTrue(unlocking.scriptSig.isNotEmpty())
            assertTrue(unlocking.witness.isEmpty())
            // Minimal push of DER signature + SIGHASH_ALL, then public key.
            val signatureLength = unlocking.scriptSig[0].toInt() and 0xff
            assertEquals(1 + signatureLength + 1 + 33, unlocking.scriptSig.size)
            assertEquals(0x01, unlocking.scriptSig[signatureLength + 1].toInt() and 0xff)
            assertArrayEquals(hex(publicKey.publicKeyHex),
                unlocking.scriptSig.copyOfRange(signatureLength + 2, unlocking.scriptSig.size))
        } finally {
            imported.clear()
        }
    }

    @Test
    fun buildsNativeP2wpkhWitnessAndEmptyScriptSig() {
        val imported = BitcoinCoreWif.decodeMainnetWif(wif)
        try {
            val publicKey = BitcoinCoreKeyDerivation.derive(imported)
            val hash = hash160(hex(publicKey.publicKeyHex))
            val scriptPubKey = hex("0014") + hash
            val unlocking = BitcoinCoreInputUnlocking.signP2wpkh(
                imported, ByteArray(32) { (it + 1).toByte() }, scriptPubKey
            )

            assertTrue(unlocking.scriptSig.isEmpty())
            assertEquals(2, unlocking.witness.size)
            assertEquals(33, unlocking.witness[1].size)
            assertTrue(unlocking.witness[0].last() == 0x01.toByte())
        } finally {
            imported.clear()
        }
    }

    private fun hash160(value: ByteArray): ByteArray {
        val sha = java.security.MessageDigest.getInstance("SHA-256").digest(value)
        val digest = org.bouncycastle.crypto.digests.RIPEMD160Digest()
        digest.update(sha, 0, sha.size)
        return ByteArray(digest.digestSize).also { digest.doFinal(it, 0) }
    }

    private fun hex(value: String): ByteArray =
        ByteArray(value.length / 2) { index ->
            value.substring(index * 2, index * 2 + 2).toInt(16).toByte()
        }
}
