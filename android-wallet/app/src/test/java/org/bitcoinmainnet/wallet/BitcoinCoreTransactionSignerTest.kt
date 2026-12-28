package org.bitcoinmainnet.wallet

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class BitcoinCoreTransactionSignerTest {
    private val wif = "KwDiBf89QgGbjEhKnhXJuH7LrciVrZi3qYjgd9M7rFU73sVHnoWn"

    @Test
    fun signsAndSerializesNativeP2wpkhSpendLocally() {
        val key = BitcoinCoreWif.decodeMainnetWif(wif)
        try {
            val publicKey = BitcoinCoreKeyDerivation.derive(key)
            val pub = hex(publicKey.publicKeyHex)
            val hash = hash160(pub)
            val prevoutScript = hex("0014") + hash
            val destinationScript = hex("0014" + "33".repeat(20))
            val outpoint = ByteArray(32) { 0x42.toByte() } + byteArrayOf(0, 0, 0, 0)

            val signed = BitcoinCoreTransactionSigner.sign(
                version = 2,
                inputs = listOf(
                    BitcoinCoreTransactionSigner.SpendInput(
                        outpoint = outpoint,
                        sequence = 0xffff_fffdL,
                        previousOutputAmountSatoshis = 100_000L,
                        previousOutputScriptPubKey = prevoutScript,
                        spendType = BitcoinCoreTransactionSigner.SpendType.P2WPKH,
                        key = key
                    )
                ),
                outputs = listOf(
                    BitcoinCoreTransactionSigner.SpendOutput(99_000L, destinationScript)
                ),
                lockTime = 0,
                expectedFeeSatoshis = 1_000L,
                maximumFeeSatoshis = 2_000L
            )

            assertEquals(1_000L, signed.feeSatoshis)
            assertTrue(signed.rawTransactionHex.isNotEmpty())
            assertTrue(signed.txid.matches(Regex("^[0-9a-f]{64}$")))
            assertTrue(signed.wtxid.matches(Regex("^[0-9a-f]{64}$")))
            BitcoinCoreTransactionFormat.requireWellFormed(signed.rawTransaction)
        } finally {
            key.clear()
        }
    }

    @Test
    fun signsAndSerializesLegacyP2pkhSpendLocally() {
        val key = BitcoinCoreWif.decodeMainnetWif(wif)
        try {
            val publicKey = BitcoinCoreKeyDerivation.derive(key)
            val prevoutScript = hex("76a914") + hash160(hex(publicKey.publicKeyHex)) + hex("88ac")
            val destinationScript = hex("76a914" + "55".repeat(20) + "88ac")
            val signed = BitcoinCoreTransactionSigner.sign(
                version = 2,
                inputs = listOf(
                    BitcoinCoreTransactionSigner.SpendInput(
                        outpoint = ByteArray(32) { 0x24.toByte() } + byteArrayOf(1, 0, 0, 0),
                        sequence = 0xffff_ffffL,
                        previousOutputAmountSatoshis = 75_000L,
                        previousOutputScriptPubKey = prevoutScript,
                        spendType = BitcoinCoreTransactionSigner.SpendType.P2PKH,
                        key = key
                    )
                ),
                outputs = listOf(
                    BitcoinCoreTransactionSigner.SpendOutput(74_000L, destinationScript)
                ),
                lockTime = 0,
                expectedFeeSatoshis = 1_000L,
                maximumFeeSatoshis = 2_000L
            )
            assertEquals(1_000L, signed.feeSatoshis)
            assertTrue(signed.rawTransactionHex.isNotEmpty())
            assertEquals(signed.txid, signed.wtxid)
            BitcoinCoreTransactionFormat.requireWellFormed(signed.rawTransaction)
        } finally {
            key.clear()
        }
    }

    @Test
    fun rejectsFeeMismatchBeforeSigning() {
        val key = BitcoinCoreWif.decodeMainnetWif(wif)
        try {
            val publicKey = BitcoinCoreKeyDerivation.derive(key)
            val prevoutScript = hex("0014") + hash160(hex(publicKey.publicKeyHex))
            var rejected = false
            try {
                BitcoinCoreTransactionSigner.sign(
                    2,
                    listOf(
                        BitcoinCoreTransactionSigner.SpendInput(
                            ByteArray(36), 0xffff_ffffL, 10_000L, prevoutScript,
                            BitcoinCoreTransactionSigner.SpendType.P2WPKH, key
                        )
                    ),
                    listOf(
                        BitcoinCoreTransactionSigner.SpendOutput(
                            8_000L, hex("0014" + "44".repeat(20))
                        )
                    ),
                    0,
                    expectedFeeSatoshis = 1_000L,
                    maximumFeeSatoshis = 2_000L
                )
            } catch (_: IllegalArgumentException) {
                rejected = true
            }
            assertTrue(rejected)
        } finally {
            key.clear()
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
