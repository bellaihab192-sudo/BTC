package org.bitcoinmainnet.wallet

import org.bouncycastle.crypto.digests.RIPEMD160Digest
import java.math.BigInteger
import java.security.MessageDigest
import java.util.Locale

/**
 * Converts standard Bitcoin Mainnet destination addresses into their exact
 * scriptPubKey. This does not prove that the wallet controls the destination
 * or that it can spend any corresponding output.
 */
internal object BitcoinCoreScriptTemplate {
    enum class OutputType { P2PKH, P2SH, P2WPKH, P2WSH, P2TR }

    data class OutputScript(val type: OutputType, val bytes: ByteArray) {
        val hex: String get() = bytes.joinToString("") { "%02x".format(it) }
    }

    /**
     * Returns exact scriptPubKey bytes for standard Mainnet Base58Check and
     * SegWit v0/v1 addresses. P2WSH is recognized as an output only.
     */
    fun destination(address: String): OutputScript {
        require(MainnetDestinationValidator.validate(
            MainnetDestinationValidator.Network.BITCOIN_CORE, address
        )) { "Destination is not a valid Bitcoin Mainnet address" }

        if (address.startsWith("1") || address.startsWith("3")) {
            val payload = decodeBase58Check(address)
            val hash = payload.copyOfRange(1, 21)
            return when (payload[0].toInt() and 0xff) {
                0x00 -> OutputScript(OutputType.P2PKH,
                    byteArrayOf(0x76, 0xa9.toByte(), 0x14) + hash +
                        byteArrayOf(0x88.toByte(), 0xac.toByte()))
                0x05 -> OutputScript(OutputType.P2SH,
                    byteArrayOf(0xa9.toByte(), 0x14) + hash + byteArrayOf(0x87.toByte()))
                else -> throw IllegalArgumentException("Unsupported Bitcoin Mainnet Base58 version")
            }
        }

        val decoded = decodeSegwit(address)
        val versionOpcode = if (decoded.first == 0) 0 else 0x50 + decoded.first
        val program = decoded.second
        val type = when {
            decoded.first == 0 && program.size == 20 -> OutputType.P2WPKH
            decoded.first == 0 && program.size == 32 -> OutputType.P2WSH
            decoded.first == 1 && program.size == 32 -> OutputType.P2TR
            else -> throw IllegalArgumentException("This wallet does not support this SegWit output type")
        }
        return OutputScript(type, byteArrayOf(versionOpcode.toByte(), program.size.toByte()) + program)
    }

    /**
     * Conservative standard input vbytes for supported key-path templates.
     * P2SH/P2WSH are deliberately not guessed: their redeem/witness scripts
     * determine the actual spend size and signing algorithm.
     */
    fun standardInputVbytes(type: OutputType, compressedPublicKey: Boolean = true): Int =
        when (type) {
            OutputType.P2PKH -> if (compressedPublicKey) 148 else 180
            OutputType.P2WPKH -> 68
            OutputType.P2TR -> 58
            OutputType.P2SH, OutputType.P2WSH ->
                throw IllegalArgumentException("P2SH/P2WSH input size requires the exact redeem/witness script")
        }

    private fun decodeBase58Check(value: String): ByteArray {
        val alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
        var number = BigInteger.ZERO
        for (char in value) {
            val digit = alphabet.indexOf(char)
            require(digit >= 0) { "Invalid Base58 character" }
            number = number.multiply(BigInteger.valueOf(58)).add(BigInteger.valueOf(digit.toLong()))
        }
        val raw = number.toByteArray().let {
            if (it.isNotEmpty() && it[0] == 0.toByte()) it.copyOfRange(1, it.size) else it
        }
        val decoded = ByteArray(value.takeWhile { it == '1' }.length) + raw
        require(decoded.size == 25) { "Invalid Base58Check payload length" }
        val payload = decoded.copyOfRange(0, 21)
        val checksum = sha256(sha256(payload)).copyOfRange(0, 4)
        require(MessageDigest.isEqual(checksum, decoded.copyOfRange(21, 25))) {
            "Invalid Base58Check checksum"
        }
        return payload
    }

    private fun decodeSegwit(value: String): Pair<Int, ByteArray> {
        val normalized = value.lowercase(Locale.ROOT)
        val separator = normalized.lastIndexOf('1')
        val hrp = normalized.substring(0, separator)
        require(hrp == "bc") { "Only Bitcoin Mainnet SegWit addresses are supported" }
        val data = normalized.substring(separator + 1).map { c ->
            BECH32.indexOf(c).also { require(it >= 0) { "Invalid Bech32 character" } }
        }
        val payload = data.dropLast(6)
        val version = payload.first()
        val program = convertBits(payload.drop(1), 5, 8)
        require(program.size in 2..40) { "Invalid SegWit witness program length" }
        val constant = if (version == 0) 1 else BECH32M
        require(polymod(expandHrp(hrp) + data) == constant) { "Invalid Bech32 checksum" }
        return version to program
    }

    private fun convertBits(data: List<Int>, from: Int = 5, to: Int = 8): ByteArray {
        var accumulator = 0
        var bits = 0
        val result = ArrayList<Byte>()
        val maxValue = (1 shl to) - 1
        val maxAccumulator = (1 shl (from + to - 1)) - 1
        for (value in data) {
            require(value in 0 until (1 shl from)) { "Invalid witness data value" }
            accumulator = ((accumulator shl from) or value) and maxAccumulator
            bits += from
            while (bits >= to) {
                bits -= to
                result.add(((accumulator ushr bits) and maxValue).toByte())
            }
        }
        require(bits < from && ((accumulator shl (to - bits)) and maxValue) == 0) {
            "Invalid SegWit padding"
        }
        return result.toByteArray()
    }

    private fun expandHrp(hrp: String): List<Int> =
        hrp.map { it.code shr 5 } + listOf(0) + hrp.map { it.code and 31 }

    private fun polymod(values: List<Int>): Int {
        val generators = intArrayOf(0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3)
        var checksum = 1
        for (value in values) {
            val top = checksum ushr 25
            checksum = ((checksum and 0x1ffffff) shl 5) xor value
            for (i in 0..4) if (((top ushr i) and 1) != 0) checksum = checksum xor generators[i]
        }
        return checksum
    }

    private fun sha256(bytes: ByteArray): ByteArray = MessageDigest.getInstance("SHA-256").digest(bytes)

    private const val BECH32 = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"
    private const val BECH32M = 0x2bc830a3
}
