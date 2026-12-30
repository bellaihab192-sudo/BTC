package org.bitcoinmainnet.wallet

import java.io.ByteArrayOutputStream
import java.security.MessageDigest

/**
 * Canonical Bitcoin wire serializer for legacy and SegWit transactions.
 * The caller is responsible for validating scripts and signatures.
 */
internal object BitcoinCoreTransactionSerializer {
    data class Input(
        val outpoint: ByteArray,
        val scriptSig: ByteArray = ByteArray(0),
        val sequence: Long = 0xffff_ffffL,
        val witness: List<ByteArray> = emptyList()
    )

    data class Output(val valueSatoshis: Long, val scriptPubKey: ByteArray)

    data class Encoded(val raw: ByteArray, val txid: String, val wtxid: String)

    fun serialize(version: Long, inputs: List<Input>, outputs: List<Output>, lockTime: Long): Encoded {
        require(version in 0..0xffff_ffffL && lockTime in 0..0xffff_ffffL) {
            "Transaction version and locktime must be uint32"
        }
        require(inputs.isNotEmpty() && inputs.size <= MAX_ITEMS) { "Input count is invalid" }
        require(outputs.isNotEmpty() && outputs.size <= MAX_ITEMS) { "Output count is invalid" }
        require(inputs.all { it.outpoint.size == 36 && it.sequence in 0..0xffff_ffffL }) {
            "Input outpoint or sequence is invalid"
        }
        require(inputs.all { it.scriptSig.size <= MAX_SCRIPT_BYTES && it.witness.size <= MAX_ITEMS &&
            it.witness.all { item -> item.size <= MAX_SCRIPT_BYTES } }) { "Input script or witness is too large" }
        require(outputs.all { it.valueSatoshis in 0..MAX_MONEY && it.scriptPubKey.size <= MAX_SCRIPT_BYTES }) {
            "Output amount or script is invalid"
        }
        require(outputs.fold(0L) { sum, output ->
            require(sum <= MAX_MONEY - output.valueSatoshis) { "Output total exceeds Bitcoin supply" }
            sum + output.valueSatoshis
        } <= MAX_MONEY) { "Output total exceeds Bitcoin supply" }

        val hasWitness = inputs.any { it.witness.isNotEmpty() }
        val stripped = ByteArrayOutputStream()
        stripped.write(uint32LE(version))
        stripped.write(compactSize(inputs.size))
        for (input in inputs) writeInput(stripped, input, input.scriptSig)
        writeOutputs(stripped, outputs)
        stripped.write(uint32LE(lockTime))
        val strippedBytes = stripped.toByteArray()

        val full = if (!hasWitness) strippedBytes else ByteArrayOutputStream().also { stream ->
            stream.write(uint32LE(version))
            stream.write(byteArrayOf(0, 1))
            stream.write(compactSize(inputs.size))
            for (input in inputs) writeInput(stream, input, input.scriptSig)
            writeOutputs(stream, outputs)
            for (input in inputs) {
                stream.write(compactSize(input.witness.size))
                for (item in input.witness) {
                    stream.write(compactSize(item.size))
                    stream.write(item)
                }
            }
            stream.write(uint32LE(lockTime))
        }.toByteArray()

        return Encoded(
            raw = full,
            txid = reverseHex(doubleSha256(strippedBytes)),
            wtxid = reverseHex(doubleSha256(full))
        )
    }

    private fun writeInput(stream: ByteArrayOutputStream, input: Input, script: ByteArray) {
        stream.write(input.outpoint)
        stream.write(compactSize(script.size))
        stream.write(script)
        stream.write(uint32LE(input.sequence))
    }

    private fun writeOutputs(stream: ByteArrayOutputStream, outputs: List<Output>) {
        stream.write(compactSize(outputs.size))
        for (output in outputs) {
            stream.write(uint64LE(output.valueSatoshis))
            stream.write(compactSize(output.scriptPubKey.size))
            stream.write(output.scriptPubKey)
        }
    }

    private fun compactSize(value: Int): ByteArray = when {
        value < 253 -> byteArrayOf(value.toByte())
        value <= 0xffff -> byteArrayOf(0xfd.toByte(), value.toByte(), (value ushr 8).toByte())
        else -> byteArrayOf(
            0xfe.toByte(), value.toByte(), (value ushr 8).toByte(),
            (value ushr 16).toByte(), (value ushr 24).toByte()
        )
    }

    private fun uint32LE(value: Long): ByteArray =
        ByteArray(4) { index -> (value ushr (8 * index)).toByte() }

    private fun uint64LE(value: Long): ByteArray =
        ByteArray(8) { index -> (value ushr (8 * index)).toByte() }

    private fun doubleSha256(bytes: ByteArray): ByteArray {
        val digest = MessageDigest.getInstance("SHA-256")
        return digest.digest(digest.digest(bytes))
    }

    private fun reverseHex(bytes: ByteArray): String =
        bytes.reversedArray().joinToString("") { "%02x".format(it) }

    private const val MAX_ITEMS = 100_000
    private const val MAX_SCRIPT_BYTES = 4_000_000
    private const val MAX_MONEY = 2_100_000_000_000_000L
}
