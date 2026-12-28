package org.bitcoinmainnet.wallet

import android.content.ContentResolver
import android.net.Uri
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import android.util.JsonReader
import android.util.JsonToken
import java.io.ByteArrayInputStream
import java.io.InputStreamReader
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import java.security.KeyStore
import java.security.MessageDigest
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.SecretKeyFactory
import javax.crypto.spec.PBEKeySpec
import org.json.JSONObject
import org.bouncycastle.crypto.params.Ed25519PrivateKeyParameters
import org.bouncycastle.crypto.params.Ed25519PublicKeyParameters
import org.bouncycastle.crypto.signers.Ed25519Signer

/**
 * Imports the legacy V31 JSON wallet once, validates it against its embedded
 * Ed25519 public key and address, then stores only AES-256-GCM ciphertext.
 * The AES key is non-exportable and retained by Android Keystore.
 */
class LegacyWalletImporter(
    private val preferenceName: String = "v31_imported_wallet",
    private val keyAlias: String = "btc-mainnet-v31-import-wrap-key"
) {
    data class ImportedIdentity(val publicKeyHex: String, val address: String)
    internal data class WalletFile(val publicKey: ByteArray, val privateKey: ByteArray, val address: String)

    fun hasImportedWallet(context: android.content.Context): Boolean =
        context.getSharedPreferences(preferenceName, android.content.Context.MODE_PRIVATE)
            .contains(CIPHERTEXT_KEY)

    fun loadImportedIdentity(context: android.content.Context): ImportedIdentity {
        val prefs = context.getSharedPreferences(preferenceName, android.content.Context.MODE_PRIVATE)
        val address = prefs.getString(ADDRESS_KEY, null)
            ?: throw IllegalStateException("No imported wallet is stored on this device")
        val publicKey = prefs.getString(PUBLIC_KEY_KEY, null)
            ?: throw IllegalStateException("Imported wallet public identity is incomplete")
        require(publicKey.matches(Regex("^[0-9a-f]{64}$")) && address == v31Address(hexToBytes(publicKey))) {
            "Stored imported wallet identity failed validation"
        }
        return ImportedIdentity(publicKey, address)
    }

    /**
     * Signs a local V31 preimage with the imported software Ed25519 key.
     * The seed is decrypted only for this operation and wiped in all exit paths.
     * This method does not submit or broadcast transactions.
     */
    internal fun signImportedV31Preimage(
        context: android.content.Context,
        preimage: ByteArray
    ): ByteArray {
        val privateBytes = decryptPrivateKey(context)
        val seed = try {
            require(privateBytes.size == 64) { "Stored V31 private key has an invalid length" }
            privateBytes.copyOfRange(0, 32)
        } finally {
            privateBytes.fill(0)
        }
        try {
            val privateKey = Ed25519PrivateKeyParameters(seed, 0)
            val signer = Ed25519Signer()
            signer.init(true, privateKey)
            signer.update(preimage, 0, preimage.size)
            return signer.generateSignature()
        } finally {
            seed.fill(0)
        }
    }

    /** Returns public identity only. Private bytes are zeroed before returning. */
    fun importLegacy(uri: Uri, resolver: ContentResolver, context: android.content.Context, existingDeviceIdentity: Boolean, backupPassword: CharArray? = null): ImportedIdentity {
        require(!existingDeviceIdentity && !hasImportedWallet(context)) {
            "A wallet already exists on this device. Import will not overwrite it."
        }
        val source = resolver.openInputStream(uri) ?: throw IllegalArgumentException("Selected wallet file cannot be opened")
        val bytes = source.use { input ->
            val bounded = ByteArray(MAX_FILE_BYTES + 1)
            try {
                var total = 0
                while (total < bounded.size) {
                    val count = input.read(bounded, total, bounded.size - total)
                    if (count < 0) break
                    total += count
                }
                require(total <= MAX_FILE_BYTES) { "Wallet file exceeds the 16 KiB import limit" }
                bounded.copyOf(total)
            } finally {
                bounded.fill(0)
            }
        }
        val wallet = try {
            if (looksLikeEncryptedWebsiteBackup(bytes)) {
                require(backupPassword != null && backupPassword.isNotEmpty()) { "The selected backup is encrypted; enter its password." }
                decryptWebsiteBackup(bytes, backupPassword)
            } else {
                parseAndValidate(bytes)
            }
        } finally {
            bytes.fill(0)
        }
        try {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.ENCRYPT_MODE, wrappingKey())
            cipher.updateAAD(wallet.address.toByteArray(StandardCharsets.UTF_8))
            val ciphertext = cipher.doFinal(wallet.privateKey)
            val prefs = context.getSharedPreferences(preferenceName, android.content.Context.MODE_PRIVATE)
            // commit() is synchronous: success is not reported unless all fields persist.
            val saved = prefs.edit()
                .putString(PUBLIC_KEY_KEY, wallet.publicKey.toHex())
                .putString(ADDRESS_KEY, wallet.address)
                .putString(IV_KEY, Base64.encodeToString(cipher.iv, Base64.NO_WRAP))
                .putString(CIPHERTEXT_KEY, Base64.encodeToString(ciphertext, Base64.NO_WRAP))
                .commit()
            require(saved) { "Encrypted wallet could not be stored" }
            return ImportedIdentity(wallet.publicKey.toHex(), wallet.address)
        } finally {
            wallet.privateKey.fill(0)
            wallet.publicKey.fill(0)
        }
    }

    /** Decrypts only for a bounded local operation; caller must zero the returned bytes. */
    internal fun decryptPrivateKey(context: android.content.Context): ByteArray {
        val prefs = context.getSharedPreferences(preferenceName, android.content.Context.MODE_PRIVATE)
        val address = prefs.getString(ADDRESS_KEY, null) ?: error("Imported wallet is missing")
        val iv = Base64.decode(prefs.getString(IV_KEY, null) ?: error("Encrypted wallet IV is missing"), Base64.NO_WRAP)
        val encrypted = Base64.decode(prefs.getString(CIPHERTEXT_KEY, null) ?: error("Encrypted wallet data is missing"), Base64.NO_WRAP)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, wrappingKey(), GCMParameterSpec(128, iv))
        cipher.updateAAD(address.toByteArray(StandardCharsets.UTF_8))
        return cipher.doFinal(encrypted)
    }


    private fun looksLikeEncryptedWebsiteBackup(input: ByteArray): Boolean =
        try {
            JSONObject(String(input, StandardCharsets.UTF_8)).optString("format") == "btc-wallet-backup-v1"
        } catch (_: Exception) { false }

    /**
     * Website export format: PBKDF2-SHA256 (310,000 iterations) + AES-256-GCM.
     * The website stores a 32-byte Ed25519 seed and 32-byte raw public key.
     * Convert that pair into the V31 importer's 64-byte seed||public representation.
     */
    internal fun decryptWebsiteBackup(input: ByteArray, password: CharArray): WalletFile {
        require(input.isNotEmpty() && input.size <= MAX_FILE_BYTES) { "Wallet backup is empty or too large" }
        val root = JSONObject(String(input, StandardCharsets.UTF_8))
        require(root.optString("format") == "btc-wallet-backup-v1") { "Unsupported encrypted wallet backup format" }
        require(root.optString("kdf") == "PBKDF2-SHA256-310000") { "Unsupported wallet backup key derivation format" }
        require(root.optString("cipher") == "AES-256-GCM") { "Unsupported wallet backup encryption format" }
        val salt = Base64.decode(root.getString("salt"), Base64.DEFAULT)
        val iv = Base64.decode(root.getString("iv"), Base64.DEFAULT)
        val ciphertext = Base64.decode(root.getString("ciphertext"), Base64.DEFAULT)
        require(salt.size == 16 && iv.size == 12) { "Wallet backup encryption parameters are invalid" }
        require(ciphertext.size in 17..MAX_FILE_BYTES) { "Encrypted wallet payload has an invalid size" }
        val spec = PBEKeySpec(password, salt, WEBSITE_PBKDF2_ITERATIONS, 256)
        val aesKey = try {
            SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256").generateSecret(spec).encoded
        } finally {
            spec.clearPassword()
        }
        var plain: ByteArray? = null
        try {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, javax.crypto.spec.SecretKeySpec(aesKey, "AES"), GCMParameterSpec(128, iv))
            plain = cipher.doFinal(ciphertext)
            val payload = JSONObject(String(plain, StandardCharsets.UTF_8))
            val seed = Base64.decode(payload.getString("privateKey"), Base64.DEFAULT)
            val publicKey = Base64.decode(payload.getString("publicKey"), Base64.DEFAULT)
            try {
                require(seed.size == 32 && publicKey.size == 32) { "Backup key material has an invalid length" }
                val derivedPublic = Ed25519PrivateKeyParameters(seed, 0).generatePublicKey().encoded
                require(MessageDigest.isEqual(derivedPublic, publicKey)) { "Backup private key does not match its public key" }
                val privateKey = ByteArray(64)
                System.arraycopy(seed, 0, privateKey, 0, 32)
                System.arraycopy(publicKey, 0, privateKey, 32, 32)
                val address = v31Address(publicKey)
                val json = JSONObject()
                    .put("public_key", publicKey.toHex())
                    .put("private_key", privateKey.toHex())
                    .put("address", address)
                    .toString()
                    .toByteArray(StandardCharsets.UTF_8)
                try {
                    return parseAndValidate(json)
                } finally {
                    privateKey.fill(0)
                    json.fill(0)
                }
            } finally {
                seed.fill(0)
                publicKey.fill(0)
            }
        } catch (error: Exception) {
            throw IllegalArgumentException(
                if (error is javax.crypto.AEADBadTagException) "Backup password is incorrect or the file was modified"
                else "Encrypted wallet backup validation failed: ${error.message ?: "invalid backup"}",
                error
            )
        } finally {
            aesKey.fill(0)
            plain?.fill(0)
            salt.fill(0)
            iv.fill(0)
            ciphertext.fill(0)
        }
    }

    internal fun parseAndValidate(input: ByteArray): WalletFile {
        require(input.isNotEmpty() && input.size <= MAX_FILE_BYTES) { "Wallet file is empty or too large" }
        val decoder = StandardCharsets.UTF_8.newDecoder()
            .onMalformedInput(CodingErrorAction.REPORT)
            .onUnmappableCharacter(CodingErrorAction.REPORT)
        val fields = LinkedHashMap<String, String>()
        JsonReader(InputStreamReader(ByteArrayInputStream(input), decoder)).use { reader ->
            reader.isLenient = false
            reader.beginObject()
            while (reader.hasNext()) {
                val name = reader.nextName()
                require(name == "public_key" || name == "private_key" || name == "address") {
                    "Unexpected wallet JSON field"
                }
                require(!fields.containsKey(name)) { "Duplicate wallet JSON field: $name" }
                require(reader.peek() == JsonToken.STRING) { "Wallet JSON fields must be strings" }
                fields[name] = reader.nextString()
            }
            reader.endObject()
            require(reader.peek() == JsonToken.END_DOCUMENT) { "Trailing data after wallet JSON" }
        }
        require(fields.keys == setOf("public_key", "private_key", "address")) { "Wallet JSON is missing required fields" }
        val publicKey = decodeHex(fields.getValue("public_key"), 32, "public_key")
        val privateKey = decodeHex(fields.getValue("private_key"), 64, "private_key")
        val address = fields.getValue("address")
        try {
            require(MessageDigest.isEqual(publicKey, privateKey.copyOfRange(32, 64))) {
                "Private key's embedded public key does not match public_key"
            }
            require(address == v31Address(publicKey)) { "Wallet address does not match its public key" }
            verifyPrivateKeyMatchesPublic(privateKey.copyOfRange(0, 32), publicKey)
            return WalletFile(publicKey, privateKey, address)
        } catch (error: Exception) {
            publicKey.fill(0)
            privateKey.fill(0)
            throw error
        }
    }

    private fun verifyPrivateKeyMatchesPublic(seed: ByteArray, rawPublic: ByteArray) {
        try {
            val privateKey = Ed25519PrivateKeyParameters(seed, 0)
            val derivedPublic = privateKey.generatePublicKey().encoded
            require(MessageDigest.isEqual(derivedPublic, rawPublic)) {
                "Private key does not match public key"
            }
            val publicKey = Ed25519PublicKeyParameters(rawPublic, 0)
            val challenge = "V31 legacy wallet import key check".toByteArray(StandardCharsets.UTF_8)
            val signer = Ed25519Signer()
            signer.init(true, privateKey)
            signer.update(challenge, 0, challenge.size)
            val proof = signer.generateSignature()
            val verifier = Ed25519Signer()
            verifier.init(false, publicKey)
            verifier.update(challenge, 0, challenge.size)
            require(verifier.verifySignature(proof)) { "Private key does not match public key" }
            seed.fill(0)
        } catch (error: Exception) {
            seed.fill(0)
            throw IllegalArgumentException("This Android provider cannot validate V31 Ed25519 imports", error)
        }
    }

    private fun wrappingKey(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        val existing = store.getKey(keyAlias, null)
        if (existing != null) return existing as SecretKey
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        generator.init(
            KeyGenParameterSpec.Builder(
                keyAlias,
                KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT
            ).setKeySize(256)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setRandomizedEncryptionRequired(true)
                .build()
        )
        return generator.generateKey()
    }

    private fun decodeHex(value: String, size: Int, field: String): ByteArray {
        require(value.matches(Regex("^[0-9a-fA-F]{${size * 2}}$"))) { "$field must be exactly ${size * 2} hexadecimal characters" }
        return ByteArray(size) { index -> value.substring(index * 2, index * 2 + 2).toInt(16).toByte() }
    }

    private fun v31Address(publicKey: ByteArray): String {
        require(publicKey.size == 32) { "V31 Ed25519 public key must be 32 bytes" }
        val digest = MessageDigest.getInstance("SHA-256").digest(publicKey)
        return "btc" + digest.toHex()
    }

    private fun hexToBytes(value: String): ByteArray =
        ByteArray(value.length / 2) { index -> value.substring(index * 2, index * 2 + 2).toInt(16).toByte() }

    private fun ByteArray.toHex(): String = joinToString("") { "%02x".format(it) }

    private companion object {
        const val MAX_FILE_BYTES = 16 * 1024
        const val WEBSITE_PBKDF2_ITERATIONS = 310_000
        const val PUBLIC_KEY_KEY = "public_key"
        const val ADDRESS_KEY = "address"
        const val IV_KEY = "iv"
        const val CIPHERTEXT_KEY = "private_key_aes_gcm"
    }
}
