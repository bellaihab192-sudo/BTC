package org.bitcoinmainnet.wallet

import androidx.test.ext.junit.runners.AndroidJUnit4
import org.bitcoinmainnet.wallet.security.V31WalletCompatibility
import org.bitcoinmainnet.wallet.security.V31SigningPreimage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class V31WalletCompatibilityInstrumentedTest {
    @Test
    fun derivesTheConsensusAddressFromRawEd25519PublicKey() {
        val publicKey = hex("03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8")
        assertEquals(
            "btc56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c",
            V31WalletCompatibility.addressFromPublicKey(publicKey)
        )
    }

    @Test
    fun verifiesTheV31ConsensusGoldenSignature() {
        val publicKey = hex("03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8")
        val signature = hex("c7c187907c37b641f6989f3367ec8e3e7b3c7b6bc72cd84bcd0bddbdf8d6ee5b829f0ac8987ac0ddd589611a5e2ebdaea53ec0aebd99cc9510a9bf89306dd609")
        val tx = V31SigningPreimage.Transaction(
            inputs = listOf(
                V31SigningPreimage.Input(
                    V31SigningPreimage.Outpoint("1".repeat(64), 1),
                    publicKey = "03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8"
                )
            ),
            outputs = listOf(
                V31SigningPreimage.Output(
                    123456789,
                    "btc56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c"
                )
            )
        )
        val signingPreimage = V31SigningPreimage.forInput(tx, 0)

        assertTrue(V31WalletCompatibility.verifyEd25519(publicKey, signingPreimage, signature))
        assertFalse(V31WalletCompatibility.verifyEd25519(publicKey, signingPreimage + byteArrayOf(0), signature))
    }

    @Test
    fun rejectsMalformedKeyAndSignatureLengths() {
        org.junit.Assert.assertThrows(IllegalArgumentException::class.java) {
            V31WalletCompatibility.addressFromPublicKey(ByteArray(31))
        }
        org.junit.Assert.assertThrows(IllegalArgumentException::class.java) {
            V31WalletCompatibility.verifyEd25519(ByteArray(32), byteArrayOf(1), ByteArray(63))
        }
    }

    private fun hex(value: String): ByteArray =
        value.chunked(2).map { it.toInt(16).toByte() }.toByteArray()
}
