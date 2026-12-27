package org.bitcoinmainnet.wallet

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.Signature

@RunWith(AndroidJUnit4::class)
class AndroidKeystoreEd25519InstrumentedTest {
    @Test fun keystoreEd25519KeyCanSignAndVerifyExactV31BytesWhenSupported() {
        val alias = "btc-v31-instrumented-${System.currentTimeMillis()}"
        val message = """{"tx":{"inputs":[],"outputs":[],"id":""},"input":0}""".toByteArray(Charsets.UTF_8)
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        try {
            val pair = try {
                KeyPairGenerator.getInstance("Ed25519", "AndroidKeyStore").apply {
                    initialize(
                        KeyGenParameterSpec.Builder(
                            alias,
                            KeyProperties.PURPOSE_SIGN or KeyProperties.PURPOSE_VERIFY
                        ).setDigests(KeyProperties.DIGEST_NONE).build()
                    )
                }.generateKeyPair()
            } catch (unsupported: Exception) {
                assertFalse(
                    "A failed new Ed25519 request must not leave an unusable Keystore alias",
                    store.containsAlias(alias)
                )
                throw AssertionError(
                    "Android Keystore must support Ed25519 for this wallet; software-key fallback is forbidden",
                    unsupported
                )
            }

            assertNull("Private key material must remain non-exportable", pair.private.encoded)
            val signer = Signature.getInstance("Ed25519")
            signer.initSign(pair.private)
            signer.update(message)
            val signed = signer.sign()

            val verifier = Signature.getInstance("Ed25519")
            verifier.initVerify(pair.public)
            verifier.update(message)
            assertTrue("Keystore signature must verify against the exact input bytes", verifier.verify(signed))

            val altered = message.copyOf().also { it[it.lastIndex] = '1'.code.toByte() }
            val negative = Signature.getInstance("Ed25519")
            negative.initVerify(pair.public)
            negative.update(altered)
            assertTrue("Modified transaction preimage must not verify", !negative.verify(signed))
        } finally {
            store.deleteEntry(alias)
        }
    }

    @Test fun identityCanBeLoadedAfterCreationWithoutGeneratingAnotherKey() {
        val alias = "btc-v31-restore-${System.currentTimeMillis()}"
        val signer = AndroidKeystoreEd25519Signer(alias)
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        try {
            assertFalse("Fresh alias must not appear as an existing identity", signer.hasIdentity())
            val created = try {
                signer.createOrLoadIdentity()
            } catch (unsupported: Exception) {
                throw AssertionError(
                    "Wallet identity creation requires Android Keystore Ed25519; no software fallback is permitted",
                    unsupported
                )
            }
            assertTrue(signer.hasIdentity())
            assertEquals(created, signer.loadIdentity())
            val challenge = "V31 identity restore challenge".toByteArray(Charsets.UTF_8)
            val signature = signer.signV31Preimage(challenge)
            assertTrue(signer.verifyV31Preimage(challenge, signature))
            assertFalse(signer.verifyV31Preimage(challenge + byteArrayOf(0), signature))
        } finally {
            store.deleteEntry(alias)
        }
    }
}
