package org.bitcoinmainnet.wallet.security

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * Encrypts wallet secret material at rest with a non-exportable Android Keystore AES key.
 * This is a storage primitive only; it does not derive addresses or sign transactions.
 */
class AndroidKeyVault(
    private val alias: String = DEFAULT_ALIAS
) {
    data class SealedSecret(val iv: ByteArray, val ciphertext: ByteArray)

    fun seal(plaintext: ByteArray, associatedData: ByteArray? = null): SealedSecret {
        require(plaintext.isNotEmpty()) { "Secret material must not be empty." }
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.ENCRYPT_MODE, getOrCreateKey())
        associatedData?.let(cipher::updateAAD)
        return SealedSecret(cipher.iv, cipher.doFinal(plaintext))
    }

    fun open(sealed: SealedSecret, associatedData: ByteArray? = null): ByteArray {
        require(sealed.iv.size == GCM_IV_LENGTH) { "Invalid AES-GCM IV." }
        require(sealed.ciphertext.size >= GCM_TAG_LENGTH_BYTES) { "Invalid AES-GCM ciphertext." }
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.DECRYPT_MODE, getExistingKey(), GCMParameterSpec(GCM_TAG_LENGTH_BITS, sealed.iv))
        associatedData?.let(cipher::updateAAD)
        return cipher.doFinal(sealed.ciphertext)
    }

    fun deleteKey() {
        val store = keyStore()
        if (store.containsAlias(alias)) store.deleteEntry(alias)
    }

    private fun getExistingKey(): SecretKey {
        val key = keyStore().getKey(alias, null) as? SecretKey
        return key ?: throw IllegalStateException("Wallet encryption key is not present.")
    }

    private fun getOrCreateKey(): SecretKey {
        val existing = keyStore().getKey(alias, null) as? SecretKey
        if (existing != null) return existing
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, ANDROID_KEYSTORE)
        generator.init(
            KeyGenParameterSpec.Builder(
                alias,
                KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT
            )
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .setRandomizedEncryptionRequired(true)
                .build()
        )
        return generator.generateKey()
    }

    private fun keyStore(): KeyStore =
        KeyStore.getInstance(ANDROID_KEYSTORE).apply { load(null) }

    private companion object {
        const val ANDROID_KEYSTORE = "AndroidKeyStore"
        const val DEFAULT_ALIAS = "bitcoin-mainnet-wallet-secret-v1"
        const val TRANSFORMATION = "AES/GCM/NoPadding"
        const val GCM_IV_LENGTH = 12
        const val GCM_TAG_LENGTH_BITS = 128
        const val GCM_TAG_LENGTH_BYTES = 16
    }
}
