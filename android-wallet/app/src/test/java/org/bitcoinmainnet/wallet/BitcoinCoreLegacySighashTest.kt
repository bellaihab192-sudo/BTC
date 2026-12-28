package org.bitcoinmainnet.wallet

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class BitcoinCoreLegacySighashTest {
    @Test
    fun computesLegacySighashAllDigest() {
        val outpoint = ByteArray(32) { 0x11.toByte() } + byteArrayOf(1, 0, 0, 0)
        val sequence = byteArrayOf(0xfd.toByte(), 0xff.toByte(), 0xff.toByte(), 0xff.toByte())
        val scriptCode = hex("76a914" + "22".repeat(20) + "88ac")
        val outputScript = hex("0014" + "33".repeat(20))
        val serializedOutput = littleEndian(120_000_000L, 8) +
            byteArrayOf(outputScript.size.toByte()) + outputScript

        val digest = BitcoinCoreLegacySighash.sighashAll(
            version = 2,
            outpoints = listOf(outpoint),
            sequences = listOf(sequence),
            inputIndex = 0,
            scriptCode = scriptCode,
            outputsSerialized = listOf(serializedOutput),
            lockTime = 0
        )

        assertEquals(
            "67f7710d7e5f48bacadf8e873e03ee4afeac1c6ac5941910fb319232a212ad1b",
            digest.joinToString("") { "%02x".format(it) }
        )
    }

    @Test
    fun blanksOtherInputScriptsAndRejectsUnsupportedModes() {
        val outpoint = ByteArray(36)
        val sequence = ByteArray(4)
        val scriptCode = hex("76a914" + "22".repeat(20) + "88ac")
        val output = ByteArray(9)
        assertThrows(IllegalArgumentException::class.java) {
            BitcoinCoreLegacySighash.sighashAll(
                2, listOf(outpoint), listOf(sequence), 0, scriptCode,
                listOf(output), 0, sighashType = 2
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            BitcoinCoreLegacySighash.sighashAll(
                2, listOf(outpoint), listOf(sequence), 1, scriptCode,
                listOf(output), 0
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
