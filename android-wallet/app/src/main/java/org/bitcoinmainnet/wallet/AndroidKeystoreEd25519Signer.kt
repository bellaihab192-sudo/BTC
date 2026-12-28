package org.bitcoinmainnet.wallet

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.nio.charset.StandardCharsets
import java.security.KeyStore
import java.security.MessageDigest
import java.security.SecureRandom
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import org.bouncycastle.crypto.params.Ed25519PrivateKeyParameters
import org.bouncycastle.crypto.params.Ed25519PublicKeyParameters
import org.bouncycastle.crypto.signers.Ed25519Signer

/**
 * V31 Ed25519 implemented with the audited BC lightweight primitive.
 * The 32-byte seed is encrypted at rest by a non-exportable Android Keystore
 * AES-256-GCM key. This avoids depending on device-specific native Ed25519
 * support in Android Keystore. Plaintext seed exists only during bounded
 * local key derivation/signing and is wiped on exit.
 */
class AndroidKeystoreEd25519Signer(
    private val alias: String = "btc-mainnet-v31-wallet-wrap-key",
    private val preferenceName: String = "v31_device_wallet"
) {
    data class Identity(val publicKeyHex: String, val address: String)

    fun hasIdentity(context: Context): Boolean {
        val prefs = context.getSharedPreferences(preferenceName, Context.MODE_PRIVATE)
        return prefs.contains(CIPHERTEXT_KEY) || keyStore().containsAlias(alias) || keyStore().containsAlias(LEGACY_NATIVE_ALIAS)
    }

    fun loadIdentity(context: Context): Identity {
        val prefs = context.getSharedPreferences(preferenceName, Context.MODE_PRIVATE)
        if (prefs.contains(CIPHERTEXT_KEY)) {
            val publicHex = prefs.getString(PUBLIC_KEY_KEY, null)
                ?: error("Stored wallet public key is missing")
            val address = prefs.getString(ADDRESS_KEY, null)
                ?: error("Stored wallet address is missing")
            require(publicHex.matches(Regex("^[0-9a-f]{64}$")) &&
                address == addressFromPublic(hexToBytes(publicHex))) {
                "Stored wallet identity failed V31 validation"
            }
            return Identity(publicHex, address)
        }
        // Preserve detection of keys created by the earlier native-Keystore build.
        if (keyStore().containsAlias(alias) || keyStore().containsAlias(LEGACY_NATIVE_ALIAS)) {
            throw IllegalStateException("A legacy device-bound key exists but cannot be exported for safe migration. It was not replaced.")
        }
        throw IllegalStateException("Wallet key has not been created on this device")
    }

    fun createOrLoadIdentity(context: Context): Identity {
        if (hasIdentity(context)) return loadIdentity(context)
        val seed = ByteArray(32).also { SecureRandom().nextBytes(it) }
        try {
            val privateKey = Ed25519PrivateKeyParameters(seed, 0)
            val publicKey = privateKey.generatePublicKey().encoded
            val address = addressFromPublic(publicKey)
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.ENCRYPT_MODE, wrappingKey())
            cipher.updateAAD(address.toByteArray(StandardCharsets.UTF_8))
            val encrypted = cipher.doFinal(seed)
            val saved = context.getSharedPreferences(preferenceName, Context.MODE_PRIVATE).edit()
                .putString(PUBLIC_KEY_KEY, publicKey.toHex())
                .putString(ADDRESS_KEY, address)
                .putString(IV_KEY, Base64.encodeToString(cipher.iv, Base64.NO_WRAP))
                .putString(CIPHERTEXT_KEY, Base64.encodeToString(encrypted, Base64.NO_WRAP))
                .commit()
            require(saved) { "Encrypted wallet key could not be persisted" }
            return Identity(publicKey.toHex(), address)
        } finally {
            seed.fill(0)
        }
    }

    fun signV31Preimage(context: Context, preimage: ByteArray): ByteArray {
        val seed = decryptSeed(context)
        try {
            val signer = Ed25519Signer()
            signer.init(true, Ed25519PrivateKeyParameters(seed, 0))
            signer.update(preimage, 0, preimage.size)
            return signer.generateSignature()
        } finally {
            seed.fill(0)
        }
    }

    fun verifyV31Preimage(context: Context, preimage: ByteArray, signed: ByteArray): Boolean {
        val identity = loadIdentity(context)
        val publicBytes = hexToBytes(identity.publicKeyHex)
        val verifier = Ed25519Signer()
        verifier.init(false, Ed25519PublicKeyParameters(publicBytes, 0))
        verifier.update(preimage, 0, preimage.size)
        return verifier.verifySignature(signed)
    }

    private fun decryptSeed(context: Context): ByteArray {
        val prefs = context.getSharedPreferences(preferenceName, Context.MODE_PRIVATE)
        val address = prefs.getString(ADDRESS_KEY, null) ?: error("Wallet address is missing")
        val iv = Base64.decode(prefs.getString(IV_KEY, null) ?: error("Wallet IV is missing"), Base64.NO_WRAP)
        val encrypted = Base64.decode(prefs.getString(CIPHERTEXT_KEY, null) ?: error("Encrypted wallet key is missing"), Base64.NO_WRAP)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, wrappingKey(), GCMParameterSpec(128, iv))
        cipher.updateAAD(address.toByteArray(StandardCharsets.UTF_8))
        return cipher.doFinal(encrypted).also {
            require(it.size == 32) { "Stored Ed25519 seed has an invalid length" }
        }
    }

    private fun wrappingKey(): SecretKey {
        val store = keyStore()
        val existing = store.getKey(alias, null)
        if (existing != null) return existing as SecretKey
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        generator.init(
            KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setKeySize(256)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setRandomizedEncryptionRequired(true)
                .build()
        )
        return generator.generateKey()
    }

    private fun keyStore(): KeyStore = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }

    private fun addressFromPublic(publicKey: ByteArray): String {
        require(publicKey.size == 32) { "V31 Ed25519 public key must be 32 bytes" }
        return "btc" + MessageDigest.getInstance("SHA-256").digest(publicKey).toHex()
    }

    private fun hexToBytes(value: String): ByteArray =
        ByteArray(value.length / 2) { i -> value.substring(i * 2, i * 2 + 2).toInt(16).toByte() }

    private fun ByteArray.toHex(): String = joinToString("") { "%02x".format(it) }

    private companion object {
        const val PUBLIC_KEY_KEY = "public_key"
        const val ADDRESS_KEY = "address"
        const val IV_KEY = "iv"
        const val CIPHERTEXT_KEY = "seed_aes_gcm"
        const val LEGACY_NATIVE_ALIAS = "btc-mainnet-v31-wallet-key"
    }
}
