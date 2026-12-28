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
}
