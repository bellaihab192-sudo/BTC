package org.bitcoinmainnet.wallet

import java.io.ByteArrayOutputStream
import java.security.MessageDigest

/**
 * Legacy (non-SegWit) SIGHASH_ALL digest construction.
 *
 * Callers supply wire-serialized outpoints, sequences and outputs. For each
 * input, the scriptCode is inserted only at inputIndex; all other scriptSigs
 * are blank as required by legacy SignatureHash. No signing or broadcast.
 */
internal object BitcoinCoreLegacySighash {
    private const val SIGHASH_ALL = 1

    fun sighashAll(
        version: Long,
        outpoints: List<ByteArray>,
        sequences: List<ByteArray>,
        inputIndex: Int,
        scriptCode: ByteArray,
        outputsSerialized: List<ByteArray>,
        lockTime: Long,
        sighashType: Int = SIGHASH_ALL
    ): ByteArray {
        require(sighashType == SIGHASH_ALL) { "Only SIGHASH_ALL is supported" }
        require(version in 0..0xffff_ffffL && lockTime in 0..0xffff_ffffL) {
            "Transaction version or locktime is outside uint32 range"
        }
        require(outpoints.isNotEmpty() && outpoints.size == sequences.size) {
            "Inputs and sequences must be non-empty and have equal counts"
        }
        require(outpoints.size <= MAX_ITEMS && outputsSerialized.isNotEmpty() &&
            outputsSerialized.size <= MAX_ITEMS) { "Transaction item count is invalid" }
        require(inputIndex in outpoints.indices) { "Input index is out of range" }
        require(outpoints.all { it.size == 36 }) { "Each outpoint must be 36 serialized bytes" }
        require(sequences.all { it.size == 4 }) { "Each sequence must be 4 serialized bytes" }
        require(scriptCode.size <= MAX_SCRIPT_BYTES) { "scriptCode is too large" }
        require(outputsSerialized.all { it.size >= 9 }) {
            "Each serialized output must include value and script length"
        }

        val preimage = ByteArrayOutputStream()
        preimage.write(uint32LE(version))
        preimage.write(compactSize(outpoints.size))
        for (index in outpoints.indices) {
            preimage.write(outpoints[index])
            val script = if (index == inputIndex) scriptCode else ByteArray(0)
            preimage.write(compactSize(script.size))
            preimage.write(script)
            preimage.write(sequences[index])
        }
        preimage.write(compactSize(outputsSerialized.size))
        for (output in outputsSerialized) preimage.write(output)
        preimage.write(uint32LE(lockTime))
        preimage.write(uint32LE(sighashType.toLong()))
        return doubleSha256(preimage.toByteArray())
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

    private fun doubleSha256(bytes: ByteArray): ByteArray {
        val digest = MessageDigest.getInstance("SHA-256")
        return digest.digest(digest.digest(bytes))
    }

    private const val MAX_ITEMS = 100_000
    private const val MAX_SCRIPT_BYTES = 4_000_000
}
