package org.bitcoinmainnet.wallet

import org.bouncycastle.crypto.digests.SHA256Digest
import org.bouncycastle.crypto.ec.CustomNamedCurves
import org.bouncycastle.crypto.generators.DSAKCalculator
import org.bouncycastle.crypto.params.ECDomainParameters
import org.bouncycastle.crypto.params.ECPrivateKeyParameters
import org.bouncycastle.crypto.params.ECPublicKeyParameters
import org.bouncycastle.crypto.signers.ECDSASigner
import org.bouncycastle.crypto.signers.HMacDSAKCalculator
import org.bouncycastle.crypto.signers.StandardDSAEncoding
import java.math.BigInteger

/**
 * Deterministic low-S ECDSA signing primitive for Bitcoin's secp256k1.
 *
 * The caller must supply the exact 32-byte digest required by the selected
 * Bitcoin sighash algorithm. This primitive does NOT build sighashes, scripts,
 * transactions, PSBTs, or broadcast anything.
 */
internal object BitcoinCoreEcdsaSigner {
    private val curve = CustomNamedCurves.getByName("secp256k1")
    private val domain = ECDomainParameters(curve.curve, curve.g, curve.n, curve.h)
    private val order = curve.n

    fun signDigest(
        imported: BitcoinCoreWif.ImportedKeyMaterial,
        digest32: ByteArray
    ): ByteArray {
        require(digest32.size == 32) { "Bitcoin ECDSA digest must be exactly 32 bytes" }
        require(imported.privateKey.size == 32) { "Bitcoin private key must be exactly 32 bytes" }

        val scalar = BigInteger(1, imported.privateKey)
        require(scalar.signum() > 0 && scalar < order) {
            "Bitcoin private key scalar is outside secp256k1 range"
        }

        val calculator: DSAKCalculator = HMacDSAKCalculator(SHA256Digest())
        val signer = ECDSASigner(calculator)
        signer.init(true, ECPrivateKeyParameters(scalar, domain))
        val components = signer.generateSignature(digest32)
        val r = components[0]
        var s = components[1]
        if (s > order.shiftRight(1)) s = order.subtract(s)
        require(r.signum() > 0 && r < order && s.signum() > 0 && s <= order.shiftRight(1)) {
            "ECDSA signer produced an invalid or non-canonical signature"
        }
        return StandardDSAEncoding.INSTANCE.encode(order, r, s)
    }

    fun verifyDigest(
        publicKey: ByteArray,
        digest32: ByteArray,
        derSignature: ByteArray
    ): Boolean {
        if (digest32.size != 32 || publicKey.isEmpty() || derSignature.isEmpty()) return false
        return try {
            val point = curve.curve.decodePoint(publicKey).normalize()
            if (point.isInfinity || !point.isValid) return false
            val (r, s) = StandardDSAEncoding.INSTANCE.decode(order, derSignature)
            if (r.signum() <= 0 || r >= order || s.signum() <= 0 || s > order.shiftRight(1)) {
                return false
            }
            val verifier = ECDSASigner()
            verifier.init(false, ECPublicKeyParameters(point, domain))
            verifier.verifySignature(digest32, r, s)
        } catch (_: Exception) {
            false
        }
    }
}
