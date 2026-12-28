package org.bitcoinmainnet.wallet

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class BitcoinCoreTransactionSerializerTest {
    @Test
    fun serializesLegacyTransactionAndCalculatesTxid() {
        val input = BitcoinCoreTransactionSerializer.Input(
            outpoint = ByteArray(36),
            sequence = 0xffff_ffffL
        )
        val script = hex("76a914" + "00".repeat(20) + "88ac")
        val encoded = BitcoinCoreTransactionSerializer.serialize(
            version = 2,
            inputs = listOf(input),
            outputs = listOf(BitcoinCoreTransactionSerializer.Output(1_000, script)),
            lockTime = 0
        )

        assertEquals(
            "020000000100000000000000000000000000000000000000000000000000000000000000000000000000ffffffff01e8030000000000001976a914000000000000000000000000000000000000000088ac00000000",
            encoded.raw.joinToString("") { "%02x".format(it) }
        )
        assertEquals(
            "cd2af4802677a8382c5800a0b93fa4b55e236c40bbce5972c3e7d86af61cea9d",
            encoded.txid
        )
        assertEquals(encoded.txid, encoded.wtxid)
        BitcoinCoreTransactionFormat.requireWellFormed(encoded.raw)
    }

    @Test
    fun serializesWitnessAndSeparatesTxidFromWtxid() {
        val encoded = BitcoinCoreTransactionSerializer.serialize(
            version = 2,
            inputs = listOf(
                BitcoinCoreTransactionSerializer.Input(
                    outpoint = ByteArray(36),
                    sequence = 0xffff_fffdL,
                    witness = listOf(byteArrayOf(1, 2, 3), byteArrayOf(4, 5))
                )
            ),
            outputs = listOf(
                BitcoinCoreTransactionSerializer.Output(900, hex("0014" + "11".repeat(20)))
            ),
            lockTime = 0
        )
        assertNotEquals(encoded.txid, encoded.wtxid)
        assertTrue(encoded.raw.size > 0)
        BitcoinCoreTransactionFormat.requireWellFormed(encoded.raw)
    }

    private fun hex(value: String): ByteArray =
        ByteArray(value.length / 2) { index ->
            value.substring(index * 2, index * 2 + 2).toInt(16).toByte()
        }
}
