package org.bitcoinmainnet.wallet

import org.bouncycastle.crypto.digests.RIPEMD160Digest
import org.bouncycastle.crypto.ec.CustomNamedCurves
import org.bouncycastle.crypto.params.ECDomainParameters
import java.math.BigInteger
import java.security.MessageDigest

/**
 * Derives public Bitcoin Mainnet key material from an already-decoded WIF.
 *
 * This class deliberately does not retain, return, log, or sign with the
 * private scalar. It is not a transaction signer.
 */
internal object BitcoinCoreKeyDerivation {
    private const val BASE58 = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
    private val curve = CustomNamedCurves.getByName("secp256k1")
    private val domain = ECDomainParameters(curve.curve, curve.g, curve.n, curve.h)
    private val curveOrder = curve.n

    data class PublicKeyInfo(
        val compressed: Boolean,
        val publicKeyHex: String,
        val p2pkhAddress: String,
        val p2wpkhAddress: String?
    )

    fun derive(imported: BitcoinCoreWif.ImportedKeyMaterial): PublicKeyInfo {
        require(imported.privateKey.size == 32) { "Bitcoin private key must be exactly 32 bytes" }
        val scalar = BigInteger(1, imported.privateKey)
        require(scalar.signum() > 0 && scalar < curveOrder) {
            "Bitcoin private key scalar is outside secp256k1 range"
        }

        val point = domain.g.multiply(scalar).normalize()
        require(!point.isInfinity) { "Bitcoin public key derivation produced infinity" }
        val publicKey = point.getEncoded(imported.compressed)
        val keyHash = hash160(publicKey)
        val p2pkh = base58Check(byteArrayOf(0x00) + keyHash)
        val p2wpkh = if (imported.compressed) encodeSegwitV0(keyHash) else null

        return PublicKeyInfo(
            compressed = imported.compressed,
            publicKeyHex = publicKey.toHex(),
            p2pkhAddress = p2pkh,
            p2wpkhAddress = p2wpkh
        )
    }

    private fun hash160(value: ByteArray): ByteArray {
        val sha = MessageDigest.getInstance("SHA-256").digest(value)
        val digest = RIPEMD160Digest()
        digest.update(sha, 0, sha.size)
        return ByteArray(digest.digestSize).also { digest.doFinal(it, 0) }
    }

    private fun base58Check(payload: ByteArray): String {
        val first = MessageDigest.getInstance("SHA-256").digest(payload)
        val checksum = MessageDigest.getInstance("SHA-256").digest(first).copyOfRange(0, 4)
        val input = payload + checksum
        var number = BigInteger(1, input)
        val encoded = StringBuilder()
        val radix = BigInteger.valueOf(58)
        while (number.signum() > 0) {
            val division = number.divideAndRemainder(radix)
            encoded.append(BASE58[division[1].toInt()])
            number = division[0]
        }
        for (byte in input) {
            if (byte.toInt() == 0) encoded.append('1') else break
        }
        return encoded.reverse().toString()
    }

    private fun encodeSegwitV0(program: ByteArray): String {
        require(program.size == 20) { "P2WPKH witness program must be 20 bytes" }
        val hrp = "bc"
        val data = listOf(0) + convertBits(program, 8, 5, true)
        val values = hrpExpand(hrp) + data + List(6) { 0 }
        val polymod = polymod(values) xor 1
        val checksum = (0 until 6).map { i -> (polymod ushr (5 * (5 - i))) and 31 }
        val alphabet = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"
        return hrp + "1" + (data + checksum).joinToString("") { alphabet[it].toString() }
    }

    private fun convertBits(input: ByteArray, from: Int, to: Int, pad: Boolean): List<Int> {
        var accumulator = 0
        var bits = 0
        val result = ArrayList<Int>()
        val maxValue = (1 shl to) - 1
        val maxAccumulator = (1 shl (from + to - 1)) - 1
        for (byte in input) {
            val value = byte.toInt() and 0xff
            accumulator = ((accumulator shl from) or value) and maxAccumulator
            bits += from
            while (bits >= to) {
                bits -= to
                result.add((accumulator ushr bits) and maxValue)
            }
        }
        if (pad && bits > 0) result.add((accumulator shl (to - bits)) and maxValue)
        require(pad || bits < from) { "Invalid bit conversion padding" }
        return result
    }

    private fun hrpExpand(hrp: String): List<Int> =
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

    private fun ByteArray.toHex(): String =
        joinToString("") { "%02x".format(it) }
}
