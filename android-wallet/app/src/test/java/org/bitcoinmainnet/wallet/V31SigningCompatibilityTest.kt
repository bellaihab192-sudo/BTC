package org.bitcoinmainnet.wallet

import java.security.KeyFactory
import java.security.Signature
import java.security.spec.EdECPrivateKeySpec
import java.security.spec.NamedParameterSpec
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.bouncycastle.jce.provider.BouncyCastleProvider
import org.junit.Test

/** JVM-side interoperability check against node/internal/core/wallet_signing_vectors_test.go. */
class V31SigningCompatibilityTest {
    @Test fun v31SigningPreimageAndEd25519SignatureMatchGoGoldenVector() {
        val seed = ByteArray(32) { it.toByte() }
        val provider = BouncyCastleProvider()
        val privateKey = KeyFactory.getInstance("Ed25519", provider)
            .generatePrivate(EdECPrivateKeySpec(NamedParameterSpec.ED25519, seed))

        val publicKey = "03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8"
        val address = "btc56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c"
        val txid = "11".repeat(32)
        val preimage = """{"tx":{"inputs":[{"previous":{"txid":"$txid","index":1},"public_key":"$publicKey","signature":""}],"outputs":[{"value":123456789,"address":"$address"}],"id":""},"input":0}"""

        val signer = Signature.getInstance("Ed25519", provider)
        signer.initSign(privateKey)
        signer.update(preimage.toByteArray(Charsets.UTF_8))
        val signature = signer.sign().joinToString("") { "%02x".format(it) }

        assertEquals(
            "c7c187907c37b641f6989f3367ec8e3e7b3c7b6bc72cd84bcd0bddbdf8d6ee5b829f0ac8987ac0ddd589611a5e2ebdaea53ec0aebd99cc9510a9bf89306dd609",
            signature
        )

        val signedTx = """{"inputs":[{"previous":{"txid":"$txid","index":1},"public_key":"$publicKey","signature":"$signature"}],"outputs":[{"value":123456789,"address":"$address"}],"id":""}"""
        val first = MessageDigest.getInstance("SHA-256").digest(signedTx.toByteArray(Charsets.UTF_8))
        val second = MessageDigest.getInstance("SHA-256").digest(first)
        val calculatedId = second.joinToString("") { "%02x".format(it) }
        assertEquals("ad42dc26ab9753054e3cb4ede0cd17075ea17e165cc9f1ee699d1ef5d3d6b89c", calculatedId)
    }
}
