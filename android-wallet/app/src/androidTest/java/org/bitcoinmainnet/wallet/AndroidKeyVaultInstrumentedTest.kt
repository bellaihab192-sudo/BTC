package org.bitcoinmainnet.wallet

import androidx.test.ext.junit.runners.AndroidJUnit4
import org.bitcoinmainnet.wallet.security.AndroidKeyVault
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertThrows
import org.junit.Test
import org.junit.runner.RunWith
import javax.crypto.AEADBadTagException

@RunWith(AndroidJUnit4::class)
class AndroidKeyVaultInstrumentedTest {
    private val vault = AndroidKeyVault("wallet-keystore-instrumented-test")

    @After
    fun cleanup() {
        vault.deleteKey()
    }

    @Test
    fun encryptsAndDecryptsSecretMaterial() {
        val secret = ByteArray(32) { (it + 1).toByte() }
        val context = "btc-mainnet-wallet-v1".toByteArray()
        val sealed = vault.seal(secret, context)

        assertNotEquals(secret.toList(), sealed.ciphertext.toList())
        assertArrayEquals(secret, vault.open(sealed, context))
    }

    @Test
    fun rejectsModifiedCiphertext() {
        val sealed = vault.seal(ByteArray(32) { it.toByte() })
        val changed = sealed.copy(ciphertext = sealed.ciphertext.clone().also {
            it[it.lastIndex] = (it.last().toInt() xor 1).toByte()
        })

        assertThrows(AEADBadTagException::class.java) {
            vault.open(changed)
        }
    }

    @Test
    fun rejectsWrongAssociatedData() {
        val sealed = vault.seal(byteArrayOf(1, 2, 3), "wallet-A".toByteArray())
        assertThrows(AEADBadTagException::class.java) {
            vault.open(sealed, "wallet-B".toByteArray())
        }
    }
}
