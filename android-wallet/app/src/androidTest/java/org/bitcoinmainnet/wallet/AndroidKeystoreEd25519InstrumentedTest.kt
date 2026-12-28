package org.bitcoinmainnet.wallet

import androidx.test.core.app.ApplicationProvider
import android.content.Context
import android.security.keystore.KeyProperties
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import java.security.KeyStore

@RunWith(AndroidJUnit4::class)
class AndroidKeystoreEd25519InstrumentedTest {
    @Test fun aesGcmWrappedV31IdentityCanBeCreatedReloadedAndUsedForExactSigning() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        val alias = "btc-v31-instrumented-wrap-${System.currentTimeMillis()}"
        val prefsName = "btc-v31-instrumented-prefs-${System.currentTimeMillis()}"
        val signer = AndroidKeystoreEd25519Signer(alias, prefsName)
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        val message = """{"tx":{"inputs":[],"outputs":[]},"input":0}""".toByteArray(Charsets.UTF_8)
        try {
            assertFalse(signer.hasIdentity(context))
            val created = signer.createOrLoadIdentity(context)
            assertTrue(signer.hasIdentity(context))
            assertEquals(created, signer.loadIdentity(context))
            val wrappingKey = store.getKey(alias, null)
            assertNotNull("AES wrapping key must be stored in Android Keystore", wrappingKey)
            assertEquals("AES", wrappingKey.algorithm)
            assertEquals(null, wrappingKey.encoded)

            val prefs = context.getSharedPreferences(prefsName, Context.MODE_PRIVATE)
            val encrypted = prefs.getString("seed_aes_gcm", null)
            assertNotNull(encrypted)
            assertTrue("Stored seed must be ciphertext, not a raw 32-byte seed", encrypted!!.length > 64)

            val signature = signer.signV31Preimage(context, message)
            assertEquals(64, signature.size)
            assertTrue(signer.verifyV31Preimage(context, message, signature))
            val altered = message.copyOf().also { it[it.lastIndex] = '1'.code.toByte() }
            assertFalse(signer.verifyV31Preimage(context, altered, signature))

            val reloaded = AndroidKeystoreEd25519Signer(alias, prefsName)
            assertEquals(created, reloaded.loadIdentity(context))
            assertArrayEquals(signature, reloaded.signV31Preimage(context, message).let { second ->
                // Ed25519 is deterministic for an identical seed and preimage.
                second
            })
        } finally {
            context.getSharedPreferences(prefsName, Context.MODE_PRIVATE).edit().clear().commit()
            store.deleteEntry(alias)
        }
    }
}
