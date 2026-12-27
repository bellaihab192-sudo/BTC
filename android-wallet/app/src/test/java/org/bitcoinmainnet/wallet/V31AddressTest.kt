package org.bitcoinmainnet.wallet

import java.security.MessageDigest
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Test

class V31AddressTest {
    @Test fun knownV31AddressDerivationVector() {
        val publicKey = hex("03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8")
        val digest = MessageDigest.getInstance("SHA-256").digest(publicKey)
        val address = "btc" + digest.joinToString("") { "%02x".format(it) }
        assertEquals("btc56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c", address)
    }

    @Test fun extractsRawEd25519PublicKeyFromRawProviderEncoding() {
        val raw = hex("03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8")
        assertArrayEquals(raw, AndroidKeystoreEd25519Signer.extractEd25519RawPublicKey(raw))
    }

    @Test fun extractsRawEd25519PublicKeyFromX509SubjectPublicKeyInfo() {
        val raw = hex("03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8")
        val prefix = hex("302a300506032b6570032100")
        assertArrayEquals(raw, AndroidKeystoreEd25519Signer.extractEd25519RawPublicKey(prefix + raw))
    }

    private fun hex(value: String): ByteArray =
        value.chunked(2).map { it.toInt(16).toByte() }.toByteArray()
}
