package org.bitcoinmainnet.wallet

import org.bouncycastle.jcajce.provider.digest.Keccak
import java.math.BigInteger
import java.security.MessageDigest
import java.util.Locale

/**
 * Explicit network/address validation for the wallet's independent mainnet routes.
 *
 * This class only identifies and validates destinations. It does not derive keys,
 * sign, submit, bridge, wrap, or convert assets.
 */
internal object MainnetDestinationValidator {
    enum class Network { V31_BTC, BITCOIN_CORE, ETHEREUM, BNB_SMART_CHAIN }

    fun validate(network: Network, address: String): Boolean = when (network) {
        Network.V31_BTC -> address.matches(Regex("^btc[0-9a-f]{64}$"))
        Network.BITCOIN_CORE -> isBitcoinCoreMainnetAddress(address)
        Network.ETHEREUM, Network.BNB_SMART_CHAIN -> isEvmAddress(address)
    }

    fun requireValid(network: Network, address: String) {
        require(validate(network, address)) {
            "Destination address is not valid for the explicitly selected ${network.name} mainnet"
        }
    }

    private fun isBitcoinCoreMainnetAddress(address: String): Boolean {
        if (address.isEmpty() || address.length > 90 || address != address.trim()) return false
        return when {
            address[0] == '1' || address[0] == '3' -> isValidBase58Check(address)
            address.lowercase(Locale.ROOT).startsWith("bc1") -> isValidSegwitAddress(address)
            else -> false
        }
    }

    private fun isValidBase58Check(value: String): Boolean {
        val alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
        var number = BigInteger.ZERO
        for (char in value) {
            val digit = alphabet.indexOf(char)
            if (digit < 0) return false
            number = number.multiply(BASE58).add(BigInteger.valueOf(digit.toLong()))
        }
        val raw = number.toByteArray().let {
            if (it.isNotEmpty() && it[0] == 0.toByte()) it.copyOfRange(1, it.size) else it
        }
        val leadingZeroes = value.takeWhile { it == '1' }.length
        val decoded = ByteArray(leadingZeroes) + raw
        if (decoded.size != 25) return false
        val payload = decoded.copyOfRange(0, 21)
        val version = payload[0].toInt() and 0xff
        if (version != 0x00 && version != 0x05) return false
        val first = sha256(payload)
        val checksum = sha256(first).copyOfRange(0, 4)
        return MessageDigest.isEqual(checksum, decoded.copyOfRange(21, 25))
    }

    private fun isValidSegwitAddress(value: String): Boolean {
        if (value.length !in 14..90) return false
        val hasLower = value.any { it in 'a'..'z' }
        val hasUpper = value.any { it in 'A'..'Z' }
        if (hasLower && hasUpper) return false
        val normalized = value.lowercase(Locale.ROOT)
        val separator = normalized.lastIndexOf('1')
        if (separator !in 1..(normalized.length - 7)) return false
        val hrp = normalized.substring(0, separator)
        if (hrp != "bc") return false
        val data = normalized.substring(separator + 1).map { char ->
            BECH32_ALPHABET.indexOf(char).takeIf { it >= 0 } ?: return false
        }
        if (data.size < 7) return false
        val payload = data.dropLast(6)
        val polymod = bech32Polymod(hrpExpand(hrp) + data)
        if (payload.isEmpty()) return false
        val witnessVersion = payload[0]
        if (witnessVersion !in 0..16) return false
        val encodingConstant = if (witnessVersion == 0) 1 else BECH32M
        if (polymod != encodingConstant) return false
        val program = convertBits(payload.drop(1), 5, 8, false) ?: return false
        if (program.size !in 2..40) return false
        if (witnessVersion == 0 && (program.size != 20 && program.size != 32)) return false
        // BIP-341 Taproot (witness v1) uses exactly a 32-byte witness program.
        if (witnessVersion == 1 && program.size != 32) return false
        return true
    }

    private fun isEvmAddress(value: String): Boolean {
        if (!value.matches(Regex("^0x[0-9a-fA-F]{40}$"))) return false
        val body = value.substring(2)
        if (body == body.lowercase(Locale.ROOT) || body == body.uppercase(Locale.ROOT)) return true
        val hash = Keccak.Digest256().digest(body.lowercase(Locale.ROOT).toByteArray(Charsets.US_ASCII))
        for (i in body.indices) {
            val nibble = if (i % 2 == 0) (hash[i / 2].toInt() ushr 4) and 0x0f else hash[i / 2].toInt() and 0x0f
            val shouldUpper = nibble >= 8
            if (body[i].isLetter() && body[i].isUpperCase() != shouldUpper) return false
        }
        return true
    }

    private fun convertBits(data: List<Int>, from: Int, to: Int, pad: Boolean): ByteArray? {
        var accumulator = 0
        var bits = 0
        val result = ArrayList<Byte>()
        val maxValue = (1 shl to) - 1
        val maxAccumulator = (1 shl (from + to - 1)) - 1
        for (value in data) {
            if (value < 0 || (value ushr from) != 0) return null
            accumulator = ((accumulator shl from) or value) and maxAccumulator
            bits += from
            while (bits >= to) {
                bits -= to
                result.add(((accumulator ushr bits) and maxValue).toByte())
            }
        }
        if (pad) {
            if (bits > 0) result.add(((accumulator shl (to - bits)) and maxValue).toByte())
        } else if (bits >= from || ((accumulator shl (to - bits)) and maxValue) != 0) {
            return null
        }
        return result.toByteArray()
    }

    private fun hrpExpand(hrp: String): List<Int> =
        hrp.map { it.code shr 5 } + listOf(0) + hrp.map { it.code and 31 }

    private fun bech32Polymod(values: List<Int>): Int {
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

    private val BASE58 = BigInteger.valueOf(58)
    private const val BECH32M = 0x2bc830a3
    private const val BECH32_ALPHABET = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"
}
