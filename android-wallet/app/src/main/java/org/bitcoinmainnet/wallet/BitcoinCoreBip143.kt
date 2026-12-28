package org.bitcoinmainnet.wallet

import java.io.ByteArrayOutputStream
import java.security.MessageDigest

/**
 * BIP143 SIGHASH_ALL digest construction for native P2WPKH spends.
 *
 * Inputs are the exact wire-serialized outpoint (txid in little-endian order
 * followed by uint32 vout), sequence, and complete serialized outputs.
 * This helper deliberately rejects other sighash modes. It does not create
 * transaction scripts, DER signatures, witness stacks, or broadcast.
 */
internal object BitcoinCoreBip143 {
    private const val SIGHASH_ALL = 1

    fun p2wpkhSighashAll(
        version: Long,
        outpoints: List<ByteArray>,
        sequences: List<ByteArray>,
        inputIndex: Int,
        scriptCode: ByteArray,
        previousOutputAmountSatoshis: Long,
        outputsSerialized: List<ByteArray>,
        lockTime: Long,
        sighashType: Int = SIGHASH_ALL
    ): ByteArray {
        require(sighashType == SIGHASH_ALL) { "Only SIGHASH_ALL is supported by this implementation" }
        require(version in 0..0xffff_ffffL && lockTime in 0..0xffff_ffffL) {
            "Bitcoin transaction version or locktime is outside uint32 range"
        }
        require(outpoints.isNotEmpty() && outpoints.size == sequences.size) {
            "Bitcoin input outpoints and sequences must be non-empty and have equal counts"
        }
        require(inputIndex in outpoints.indices) { "Bitcoin input index is out of range" }
        require(outpoints.all { it.size == 36 }) { "Each serialized Bitcoin outpoint must be 36 bytes" }
        require(sequences.all { it.size == 4 }) { "Each Bitcoin input sequence must be 4 bytes" }
        require(scriptCode.isNotEmpty() && scriptCode.size <= 10_000) { "BIP143 scriptCode size is invalid" }
        require(previousOutputAmountSatoshis in 0..2_100_000_000_000_000L) {
            "Previous output amount is outside Bitcoin's monetary range"
        }
        require(outputsSerialized.isNotEmpty() && outputsSerialized.all { it.isNotEmpty() }) {
            "SIGHASH_ALL requires at least one complete serialized output"
        }
        require(outputsSerialized.sumOf { it.size.toLong() } <= 4_000_000L) {
            "Serialized Bitcoin outputs exceed the supported transaction size"
        }

        val hashPrevouts = doubleSha256(concat(outpoints))
        val hashSequence = doubleSha256(concat(sequences))
        val hashOutputs = doubleSha256(concat(outputsSerialized))
        val preimage = ByteArrayOutputStream()
        preimage.write(uint32LE(version))
        preimage.write(hashPrevouts)
        preimage.write(hashSequence)
        preimage.write(outpoints[inputIndex])
        preimage.write(compactSize(scriptCode.size))
        preimage.write(scriptCode)
        preimage.write(uint64LE(previousOutputAmountSatoshis))
        preimage.write(sequences[inputIndex])
        preimage.write(hashOutputs)
        preimage.write(uint32LE(lockTime))
        preimage.write(uint32LE(sighashType.toLong()))
        return doubleSha256(preimage.toByteArray())
    }

    private fun concat(parts: List<ByteArray>): ByteArray {
        val output = ByteArrayOutputStream()
        for (part in parts) output.write(part)
        return output.toByteArray()
    }

    private fun uint32LE(value: Long): ByteArray =
        ByteArray(4) { index -> (value ushr (8 * index)).toByte() }

    private fun uint64LE(value: Long): ByteArray =
        ByteArray(8) { index -> (value ushr (8 * index)).toByte() }

    private fun compactSize(value: Int): ByteArray = when {
        value < 253 -> byteArrayOf(value.toByte())
        value <= 0xffff -> byteArrayOf(0xfd.toByte(), value.toByte(), (value ushr 8).toByte())
        else -> byteArrayOf(
            0xfe.toByte(), value.toByte(), (value ushr 8).toByte(),
            (value ushr 16).toByte(), (value ushr 24).toByte()
        )
    }

    private fun doubleSha256(bytes: ByteArray): ByteArray {
        val digest = MessageDigest.getInstance("SHA-256")
        return digest.digest(digest.digest(bytes))
    }
}
