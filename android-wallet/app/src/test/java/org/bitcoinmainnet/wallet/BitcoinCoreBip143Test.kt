package org.bitcoinmainnet.wallet

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class BitcoinCoreBip143Test {
    @Test
    fun computesDeterministicSegwitV0SighashAllDigest() {
        val outpoint = ByteArray(32) { 0x11.toByte() } +
            byteArrayOf(1, 0, 0, 0)
        val sequence = byteArrayOf(0xfd.toByte(), 0xff.toByte(), 0xff.toByte(), 0xff.toByte())
        val scriptCode = hex("76a914" + "22".repeat(20) + "88ac")
        val outputScript = hex("0014" + "33".repeat(20))
        val serializedOutput = littleEndian(120_000_000L, 8) +
            byteArrayOf(outputScript.size.toByte()) + outputScript

        val digest = BitcoinCoreBip143.p2wpkhSighashAll(
            version = 2,
            outpoints = listOf(outpoint),
            sequences = listOf(sequence),
            inputIndex = 0,
            scriptCode = scriptCode,
            previousOutputAmountSatoshis = 123_456_789L,
            outputsSerialized = listOf(serializedOutput),
            lockTime = 0
        )

        assertEquals(
            "1dc37f5446337dfc32822cfb9544dc611e2d212a3154564d8a85e8b7a5131c04",
            digest.joinToString("") { "%02x".format(it) }
        )
    }

    @Test
    fun rejectsUnsupportedSighashModesAndInvalidInputIndex() {
        val outpoint = ByteArray(36)
        val sequence = ByteArray(4)
        val scriptCode = hex("76a914" + "22".repeat(20) + "88ac")
        val output = ByteArray(9) { 0 }

        assertThrows(IllegalArgumentException::class.java) {
            BitcoinCoreBip143.p2wpkhSighashAll(
                2, listOf(outpoint), listOf(sequence), 0, scriptCode,
                1000, listOf(output), 0, sighashType = 2
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            BitcoinCoreBip143.p2wpkhSighashAll(
                2, listOf(outpoint), listOf(sequence), 1, scriptCode,
                1000, listOf(output), 0
            )
        }
    }

    private fun hex(value: String): ByteArray =
        ByteArray(value.length / 2) { index ->
            value.substring(index * 2, index * 2 + 2).toInt(16).toByte()
        }

    private fun littleEndian(value: Long, bytes: Int): ByteArray =
        ByteArray(bytes) { index -> (value ushr (8 * index)).toByte() }
}
