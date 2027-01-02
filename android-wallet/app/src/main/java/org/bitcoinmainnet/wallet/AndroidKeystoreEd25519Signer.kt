package org.bitcoinmainnet.wallet

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.Signature
import java.security.MessageDigest

/** Non-exportable Ed25519 key boundary; fails closed when unsupported. */
class AndroidKeystoreEd25519Signer(
    private val alias: String = "btc-mainnet-v31-wallet-key"
) {
    data class Identity(val publicKeyHex: String, val address: String)

    fun hasIdentity(): Boolean = keyStore().containsAlias(alias)

    fun loadIdentity(): Identity {
        val store = keyStore()
        if (!store.containsAlias(alias)) {
            throw IllegalStateException("Wallet key has not been created on this device")
        }
        return identityFrom(store)
    }

    fun createOrLoadIdentity(): Identity {
        val store = keyStore()
        val existedBeforeCall = store.containsAlias(alias)
        if (!existedBeforeCall) {
            try {
                val generator = KeyPairGenerator.getInstance("Ed25519", "AndroidKeyStore")
                generator.initialize(
                    KeyGenParameterSpec.Builder(
                        alias,
                        KeyProperties.PURPOSE_SIGN or KeyProperties.PURPOSE_VERIFY
                    ).setDigests(KeyProperties.DIGEST_NONE).build()
                )
                generator.generateKeyPair()
                // Validate the generated certificate immediately. Some providers may
                // incorrectly return a different key algorithm for this request.
                return identityFrom(keyStore())
            } catch (error: Exception) {
                // Remove only a key created by this call if the provider generated an
                // unusable/non-Ed25519 entry. Never delete an identity that predated it.
                runCatching {
                    val afterFailure = keyStore()
                    if (afterFailure.containsAlias(alias)) afterFailure.deleteEntry(alias)
                }
                throw error
            }
        }
        // Existing identities are never replaced or deleted on a load/validation error.
        return identityFrom(store)
    }

    private fun identityFrom(store: KeyStore): Identity {
        val certificate = store.getCertificate(alias)
            ?: throw IllegalStateException("Keystore certificate is unavailable")
        val publicKey = certificate.publicKey
        val algorithm = publicKey.algorithm
        if (algorithm != "Ed25519" && algorithm != "EdDSA") {
            // Some Android Keystore providers/emulators may return an EC key for an
            // Ed25519 request. Never reinterpret that key as Ed25519 or sign with it.
            throw IllegalStateException(
                "Android Keystore returned $algorithm instead of Ed25519. " +
                    "This device/provider cannot create a V31-compatible wallet key; " +
                    "the existing key was left untouched and signing remains disabled."
            )
        }
        val encoded = publicKey.encoded
            ?: throw IllegalStateException("Ed25519 public-key encoding is unavailable")
        val rawPublicKey = extractEd25519RawPublicKey(encoded)
        val digest = MessageDigest.getInstance("SHA-256").digest(rawPublicKey)
        return Identity(rawPublicKey.toHex(), "btc" + digest.toHex())
    }

    fun signV31Preimage(preimage: ByteArray): ByteArray {
        val store = keyStore()
        val privateKey = store.getKey(alias, null)
            ?: throw IllegalStateException("Wallet key has not been created")
        val signature = Signature.getInstance("Ed25519")
        signature.initSign(privateKey as java.security.PrivateKey)
        signature.update(preimage)
        return signature.sign()
    }

    fun verifyV31Preimage(preimage: ByteArray, signed: ByteArray): Boolean {
        val store = keyStore()
        val certificate = store.getCertificate(alias)
            ?: throw IllegalStateException("Wallet key has not been created")
        val verifier = Signature.getInstance("Ed25519")
        verifier.initVerify(certificate.publicKey)
        verifier.update(preimage)
        return verifier.verify(signed)
    }

    private fun keyStore(): KeyStore = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }

    private fun ByteArray.toHex(): String = joinToString("") { "%02x".format(it) }

    companion object {
        private val ED25519_OID = byteArrayOf(0x06, 0x03, 0x2b, 0x65, 0x70)

        /** Accept raw 32-byte keys and X.509 SPKI Ed25519 BIT STRING encodings. */
        internal fun extractEd25519RawPublicKey(encoded: ByteArray): ByteArray {
            if (encoded.size == 32) return encoded.copyOf()
            val oidAt = encoded.indices.firstOrNull { start ->
                start + ED25519_OID.size <= encoded.size &&
                    encoded.copyOfRange(start, start + ED25519_OID.size).contentEquals(ED25519_OID)
            } ?: throw IllegalStateException(
                "Unsupported Ed25519 public-key encoding (" + encoded.size + " bytes; algorithm OID missing)"
            )
            for (index in oidAt + ED25519_OID.size until encoded.size - 34) {
                if (encoded[index] == 0x03.toByte() &&
                    encoded[index + 1] == 0x21.toByte() &&
                    encoded[index + 2] == 0x00.toByte()
                ) {
                    return encoded.copyOfRange(index + 3, index + 35)
                }
            }
            throw IllegalStateException(
                "Unsupported Ed25519 public-key encoding (" + encoded.size + " bytes; expected 32-byte key BIT STRING)"
            )
        }
    }
}
