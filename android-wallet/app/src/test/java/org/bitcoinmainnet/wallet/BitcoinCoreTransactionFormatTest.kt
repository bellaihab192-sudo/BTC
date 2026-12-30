package org.bitcoinmainnet.wallet

import org.junit.Assert.assertTrue
import org.junit.Test

class BitcoinCoreTransactionFormatTest {
    private fun bytes(hex: String) = ByteArray(hex.length / 2) { i ->
        hex.substring(i * 2, i * 2 + 2).toInt(16).toByte()
    }

    // One legacy input and one output. This is a serialization fixture only,
    // not a spendable or signed transaction and must never be broadcast.
    private val minimalLegacy = "01000000" +
        "01" + "00".repeat(32) + "ffffffff" + "00" + "ffffffff" +
        "01" + "0100000000000000" + "00" + "00000000"

    @Test
    fun acceptsStructurallyCompleteLegacyTransaction() {
        BitcoinCoreTransactionFormat.requireWellFormed(bytes(minimalLegacy))
        assertTrue(true)
    }

    @Test
    fun acceptsWitnessTransactionWithAtLeastOneWitnessStackItem() {
        val witness = "01000000000101" + "00".repeat(32) +
            "ffffffff00ffffffff" + "01" + "0100000000000000" +
            "00" + "010100" + "00000000"
        BitcoinCoreTransactionFormat.requireWellFormed(bytes(witness))
    }

    @Test
    fun rejectsSuperfluousWitnessRecordWhenAllInputStacksAreEmpty() {
        val superfluousWitness = "01000000000101" + "00".repeat(32) +
            "ffffffff00ffffffff" + "01" + "0100000000000000" +
            "00" + "00" + "00000000"
        expectRejected(superfluousWitness)
    }

    @Test
    fun rejectsTruncatedTransaction() {
        expectRejected(minimalLegacy.dropLast(2))
    }

    @Test
    fun rejectsTrailingBytes() {
        expectRejected(minimalLegacy + "00")
    }

    @Test
    fun rejectsZeroInputs() {
        val zeroInputs = "01000000" + "00" + "00000000"
        expectRejected(zeroInputs)
    }

    @Test
    fun rejectsNonCanonicalCompactSize() {
        val nonCanonicalInputCount = "01000000" + "f d00".replace(" ", "") +
            "00" + "00000000"
        expectRejected(nonCanonicalInputCount)
    }

    private fun expectRejected(hex: String) {
        var rejected = false
        try {
            BitcoinCoreTransactionFormat.requireWellFormed(bytes(hex))
        } catch (_: IllegalArgumentException) {
            rejected = true
        }
        assertTrue("Malformed transaction must be rejected", rejected)
    }
}
