package org.bitcoinmainnet.wallet

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.Signature
import java.security.MessageDigest

/**
 * Non-exportable Ed25519 key boundary. This deliberately exposes no private-key
 * bytes and fails closed when the device/provider cannot meet the V31 contract.
 */
class AndroidKeystoreEd25519Signer(
    private val alias: String = "btc-mainnet-v31-wallet-key"
) {
    data class Identity(val publicKeyHex: String, val address: String)

    fun hasIdentity(): Boolean = keyStore().containsAlias(alias)

    /** Loads the existing device identity without creating a new key. */
    fun loadIdentity(): Identity {
        val store = keyStore()
        if (!store.containsAlias(alias)) {
            throw IllegalStateException("Wallet key has not been created on this device")
        }
        return identityFrom(store)
    }

    fun createOrLoadIdentity(): Identity {
        val store = keyStore()
        if (!store.containsAlias(alias)) {
            val generator = KeyPairGenerator.getInstance("Ed25519", "AndroidKeyStore")
            generator.initialize(
                KeyGenParameterSpec.Builder(
                    alias,
                    KeyProperties.PURPOSE_SIGN or KeyProperties.PURPOSE_VERIFY
                ).setDigests(KeyProperties.DIGEST_NONE).build()
            )
            generator.generateKeyPair()
        }
        return identityFrom(keyStore())
    }

    private fun identityFrom(store: KeyStore): Identity {
        val certificate = store.getCertificate(alias)
            ?: throw IllegalStateException("Keystore certificate is unavailable")
        val encoded = certificate.publicKey.encoded
            ?: throw IllegalStateException("Keystore public key encoding is unavailable")
        val prefix = byteArrayOf(0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x03, 0x21, 0x00)
        if (encoded.size != prefix.size + 32 || !encoded.copyOfRange(0, prefix.size).contentEquals(prefix)) {
            throw IllegalStateException("Unexpected Ed25519 public-key encoding")
        }
        val rawPublicKey = encoded.copyOfRange(prefix.size, encoded.size)
        val digest = MessageDigest.getInstance("SHA-256").digest(rawPublicKey)
        return Identity(rawPublicKey.toHex(), "btc" + digest.toHex())
    }

    /** Signs exactly the caller-supplied V31 preimage bytes; no digest rewriting. */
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

    private fun ByteArray.toHex(): String =
        joinToString("") { "%02x".format(it) }
}
