package org.bitcoinmainnet.wallet.security

import java.security.KeyFactory
import java.security.MessageDigest
import java.security.Signature
import java.security.spec.X509EncodedKeySpec

/**
 * Read-only V31 cryptographic compatibility helpers.
 *
 * This deliberately verifies signatures only. It does not create or export private keys,
 * construct transaction preimages, sign transactions, or broadcast them.
 */
object V31WalletCompatibility {
    private val ed25519SubjectPublicKeyInfoPrefix =
        byteArrayOf(0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x03, 0x21, 0x00)

    fun addressFromPublicKey(publicKey: ByteArray): String {
        require(publicKey.size == ED25519_PUBLIC_KEY_BYTES) { "V31 Ed25519 public key must be 32 bytes." }
        val digest = MessageDigest.getInstance("SHA-256").digest(publicKey)
        return ADDRESS_PREFIX + digest.joinToString("") { "%02x".format(it) }
    }

    fun verifyEd25519(publicKey: ByteArray, message: ByteArray, signature: ByteArray): Boolean {
        require(publicKey.size == ED25519_PUBLIC_KEY_BYTES) { "V31 Ed25519 public key must be 32 bytes." }
        require(signature.size == ED25519_SIGNATURE_BYTES) { "V31 Ed25519 signature must be 64 bytes." }
        return try {
            val encoded = ed25519SubjectPublicKeyInfoPrefix + publicKey
            val key = KeyFactory.getInstance("Ed25519").generatePublic(X509EncodedKeySpec(encoded))
            Signature.getInstance("Ed25519").run {
                initVerify(key)
                update(message)
                verify(signature)
            }
        } catch (_: java.security.NoSuchAlgorithmException) {
            false
        } catch (_: java.security.spec.InvalidKeySpecException) {
            false
        } catch (_: java.security.InvalidKeyException) {
            false
        }
    }

    private const val ADDRESS_PREFIX = "btc"
    private const val ED25519_PUBLIC_KEY_BYTES = 32
    private const val ED25519_SIGNATURE_BYTES = 64
}
