package org.bitcoinmainnet.wallet

import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class LegacyWalletImporterInstrumentedTest {
    private val importer = LegacyWalletImporter()

    @Test fun acceptsExactV31GoWalletFileAndChecksKeyAndAddress() {
        val seed = ByteArray(32) { it.toByte() }
        val publicKey = "03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8"
        val address = "btc56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c"
        val privateKey = seed.joinToString("") { "%02x".format(it) } + publicKey
        val json = """{"public_key":"$publicKey","private_key":"$privateKey","address":"$address"}"""
        val wallet = importer.parseAndValidate(json.toByteArray(Charsets.UTF_8))
        assertEquals(publicKey, wallet.publicKey.joinToString("") { "%02x".format(it) })
        assertEquals(address, wallet.address)
        assertEquals(64, wallet.privateKey.size)
        wallet.privateKey.fill(0)
        wallet.publicKey.fill(0)
    }

    @Test fun rejectsDuplicateFieldsAndPublicKeyMismatch() {
        val publicKey = "03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8"
        val address = "btc56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c"
        val seed = ByteArray(32) { it.toByte() }
        val privateKey = seed.joinToString("") { "%02x".format(it) } + publicKey
        val duplicate = """{"public_key":"$publicKey","public_key":"$publicKey","private_key":"$privateKey","address":"$address"}"""
        assertThrows(IllegalArgumentException::class.java) {
            importer.parseAndValidate(duplicate.toByteArray(Charsets.UTF_8))
        }
        val wrongAddress = """{"public_key":"$publicKey","private_key":"$privateKey","address":"btc0000000000000000000000000000000000000000000000000000000000000000"}"""
        assertThrows(IllegalArgumentException::class.java) {
            importer.parseAndValidate(wrongAddress.toByteArray(Charsets.UTF_8))
        }
    }

    @Test fun rejectsOversizedAndMalformedUtf8WalletFiles() {
        assertThrows(IllegalArgumentException::class.java) {
            importer.parseAndValidate(ByteArray(16 * 1024 + 1) { ' '.code.toByte() })
        }
        assertThrows(Exception::class.java) {
            importer.parseAndValidate(byteArrayOf(0xc3.toByte(), 0x28))
        }
    }

    @Test fun importsEncryptedOfficialWebsiteBackupAndRejectsWrongPassword() {
        val password = "correct horse battery staple".toCharArray()
        val salt = ByteArray(16) { (it + 1).toByte() }
        val iv = ByteArray(12) { (it + 11).toByte() }
        val seed = ByteArray(32) { it.toByte() }
        val publicKey = org.bouncycastle.crypto.params.Ed25519PrivateKeyParameters(seed, 0).generatePublicKey().encoded
        val payload = org.json.JSONObject()
            .put("privateKey", android.util.Base64.encodeToString(seed, android.util.Base64.NO_WRAP))
            .put("publicKey", android.util.Base64.encodeToString(publicKey, android.util.Base64.NO_WRAP))
            .toString()
            .toByteArray(Charsets.UTF_8)
        val spec = javax.crypto.spec.PBEKeySpec(password, salt, 310_000, 256)
        val key = try {
            javax.crypto.SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256").generateSecret(spec).encoded
        } finally {
            spec.clearPassword()
        }
        val cipher = javax.crypto.Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(javax.crypto.Cipher.ENCRYPT_MODE, javax.crypto.spec.SecretKeySpec(key, "AES"), javax.crypto.spec.GCMParameterSpec(128, iv))
        val ciphertext = cipher.doFinal(payload)
        val backup = org.json.JSONObject()
            .put("format", "btc-wallet-backup-v1")
            .put("kdf", "PBKDF2-SHA256-310000")
            .put("cipher", "AES-256-GCM")
            .put("salt", android.util.Base64.encodeToString(salt, android.util.Base64.NO_WRAP))
            .put("iv", android.util.Base64.encodeToString(iv, android.util.Base64.NO_WRAP))
            .put("ciphertext", android.util.Base64.encodeToString(ciphertext, android.util.Base64.NO_WRAP))
            .toString()
            .toByteArray(Charsets.UTF_8)
        try {
            val imported = importer.decryptWebsiteBackup(backup, password)
            assertEquals(64, imported.privateKey.size)
            assertArrayEquals(publicKey, imported.publicKey)
            assertEquals("btc" + java.security.MessageDigest.getInstance("SHA-256").digest(publicKey).joinToString("") { "%02x".format(it) }, imported.address)
            imported.privateKey.fill(0)
            imported.publicKey.fill(0)
            assertThrows(IllegalArgumentException::class.java) {
                importer.decryptWebsiteBackup(backup, "wrong password".toCharArray())
            }
        } finally {
            password.fill('\\u0000')
            seed.fill(0)
            publicKey.fill(0)
            payload.fill(0)
            key.fill(0)
            backup.fill(0)
            ciphertext.fill(0)
        }
    }

}
