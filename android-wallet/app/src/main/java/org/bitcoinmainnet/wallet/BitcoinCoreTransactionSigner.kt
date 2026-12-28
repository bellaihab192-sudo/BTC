package org.bitcoinmainnet.wallet

import java.io.ByteArrayOutputStream

/**
 * Local end-to-end signer for standard P2PKH and native P2WPKH inputs.
 * The caller must provide trusted prevout data obtained from the selected
 * Bitcoin Core node and a reviewed fee/coin-selection plan.
 */
internal object BitcoinCoreTransactionSigner {
    enum class SpendType { P2PKH, P2WPKH }

    data class SpendInput(
        val outpoint: ByteArray,
        val sequence: Long,
        val previousOutputAmountSatoshis: Long,
        val previousOutputScriptPubKey: ByteArray,
        val spendType: SpendType,
        val key: BitcoinCoreWif.ImportedKeyMaterial
    )

    data class SpendOutput(val valueSatoshis: Long, val scriptPubKey: ByteArray)

    data class SignedTransaction(
        val rawTransaction: ByteArray,
        val rawTransactionHex: String,
        val txid: String,
        val wtxid: String,
        val feeSatoshis: Long
    )

    fun sign(
        version: Long,
        inputs: List<SpendInput>,
        outputs: List<SpendOutput>,
        lockTime: Long,
        expectedFeeSatoshis: Long,
        maximumFeeSatoshis: Long
    ): SignedTransaction {
        require(inputs.isNotEmpty() && outputs.isNotEmpty()) {
            "At least one Bitcoin input and output are required"
        }
        require(expectedFeeSatoshis >= 0 && maximumFeeSatoshis >= expectedFeeSatoshis) {
            "Bitcoin fee limits are invalid"
        }
        require(inputs.map { it.outpoint.toList() }.distinct().size == inputs.size) {
            "Duplicate Bitcoin input outpoints are not allowed"
        }
        val totalIn = inputs.fold(0L) { total, input ->
            require(input.previousOutputAmountSatoshis in 1..MAX_MONEY)
            Math.addExact(total, input.previousOutputAmountSatoshis)
        }
        val totalOut = outputs.fold(0L) { total, output ->
            require(output.valueSatoshis in 0..MAX_MONEY && output.scriptPubKey.isNotEmpty())
            Math.addExact(total, output.valueSatoshis)
        }
        require(totalIn >= totalOut) { "Bitcoin outputs exceed the selected input value" }
        val actualFee = totalIn - totalOut
        require(actualFee == expectedFeeSatoshis) {
            "Transaction fee does not match the reviewed fee plan"
        }
        require(actualFee <= maximumFeeSatoshis) {
            "Transaction fee exceeds the user's maximum"
        }

        val outpoints = inputs.map { it.outpoint }
        val sequences = inputs.map { uint32LE(it.sequence) }
        val serializedOutputs = outputs.map { serializeOutput(it) }
        val unlocking = inputs.mapIndexed { index, input ->
            when (input.spendType) {
                SpendType.P2PKH -> {
                    require(input.previousOutputScriptPubKey.size == 25) {
                        "P2PKH prevout scriptPubKey must be 25 bytes"
                    }
                    val digest = BitcoinCoreLegacySighash.sighashAll(
                        version, outpoints, sequences, index,
                        input.previousOutputScriptPubKey, serializedOutputs, lockTime
                    )
                    BitcoinCoreInputUnlocking.signP2pkh(
                        input.key, digest, input.previousOutputScriptPubKey
                    )
                }
                SpendType.P2WPKH -> {
                    require(input.previousOutputScriptPubKey.size == 22) {
                        "P2WPKH prevout scriptPubKey must be 22 bytes"
                    }
                    val witnessProgram = input.previousOutputScriptPubKey.copyOfRange(2, 22)
                    val scriptCode = byteArrayOf(0x76, 0xa9.toByte(), 0x14) +
                        witnessProgram + byteArrayOf(0x88.toByte(), 0xac.toByte())
                    val digest = BitcoinCoreBip143.p2wpkhSighashAll(
                        version, outpoints, sequences, index, scriptCode,
                        input.previousOutputAmountSatoshis, serializedOutputs, lockTime
                    )
                    BitcoinCoreInputUnlocking.signP2wpkh(
                        input.key, digest, input.previousOutputScriptPubKey
                    )
                }
            }
        }

        val transactionInputs = inputs.mapIndexed { index, input ->
            BitcoinCoreTransactionSerializer.Input(
                outpoint = input.outpoint,
                scriptSig = unlocking[index].scriptSig,
                sequence = input.sequence,
                witness = unlocking[index].witness
            )
        }
        val transactionOutputs = outputs.map {
            BitcoinCoreTransactionSerializer.Output(it.valueSatoshis, it.scriptPubKey)
        }
        val encoded = BitcoinCoreTransactionSerializer.serialize(
            version, transactionInputs, transactionOutputs, lockTime
        )
        BitcoinCoreTransactionFormat.requireWellFormed(encoded.raw)
        val hex = encoded.raw.joinToString("") { "%02x".format(it) }
        return SignedTransaction(encoded.raw, hex, encoded.txid, encoded.wtxid, actualFee)
    }

    private fun serializeOutput(output: SpendOutput): ByteArray =
        ByteArrayOutputStream().also { stream ->
            stream.write(uint64LE(output.valueSatoshis))
            stream.write(compactSize(output.scriptPubKey.size))
            stream.write(output.scriptPubKey)
        }.toByteArray()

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

    private const val MAX_MONEY = 2_100_000_000_000_000L
}
