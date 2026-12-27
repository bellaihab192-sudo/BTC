package org.bitcoinmainnet.wallet

import org.bitcoinmainnet.wallet.security.V31SigningPreimage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class V31SigningPreimageTest {
    @Test fun matchesExistingGoGoldenSigningPreimageByteForByte() {
        val tx = V31SigningPreimage.Transaction(
            inputs = listOf(
                V31SigningPreimage.Input(
                    V31SigningPreimage.Outpoint("1".repeat(64), 1),
                    publicKey = "03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8",
                    signature = "ignored-signature"
                )
            ),
            outputs = listOf(
                V31SigningPreimage.Output(
                    123456789,
                    "btc56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c"
                )
            ),
            id = "ignored-id"
        )
        val expected = """{"tx":{"inputs":[{"previous":{"txid":"1111111111111111111111111111111111111111111111111111111111111111","index":1},"public_key":"03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8","signature":""}],"outputs":[{"value":123456789,"address":"btc56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c"}],"id":""},"input":0}"""
        assertEquals(expected, V31SigningPreimage.forInput(tx, 0).toString(Charsets.UTF_8))
    }

    @Test fun clearsOtherInputPublicKeysAndAllSignaturesAndId() {
        val tx = V31SigningPreimage.Transaction(
            inputs = listOf(
                V31SigningPreimage.Input(V31SigningPreimage.Outpoint("1".repeat(64), 0), "key-one", "sig-one"),
                V31SigningPreimage.Input(V31SigningPreimage.Outpoint("2".repeat(64), 2), "key-two", "sig-two")
            ),
            outputs = listOf(V31SigningPreimage.Output(10, "btc" + "a".repeat(64))),
            id = "old-id"
        )
        val first = V31SigningPreimage.forInput(tx, 0).toString(Charsets.UTF_8)
        val second = V31SigningPreimage.forInput(tx, 1).toString(Charsets.UTF_8)
        assert(first.contains("\"public_key\":\"key-one\",\"signature\":\"\""))
        assert(first.contains("\"public_key\":\"\",\"signature\":\"\""))
        assert(second.contains("\"public_key\":\"\",\"signature\":\"\""))
        assert(second.contains("\"public_key\":\"key-two\",\"signature\":\"\""))
        assert(!first.contains("sig-one") && !first.contains("sig-two") && !first.contains("old-id"))
    }

    @Test fun mirrorsGoStringEscapingAndRejectsBadInputIndex() {
        val tx = V31SigningPreimage.Transaction(
            inputs = listOf(V31SigningPreimage.Input(V31SigningPreimage.Outpoint("3".repeat(64), 0), publicKey = "<&>")),
            outputs = listOf(V31SigningPreimage.Output(1, "btc" + "a".repeat(64)))
        )
        val json = V31SigningPreimage.forInput(tx, 0).toString(Charsets.UTF_8)
        assertTrue(json.contains("\\u003c\\u0026\\u003e"))
        assertThrows(IllegalArgumentException::class.java) { V31SigningPreimage.forInput(tx, 1) }
    }
    @Test fun rejectsOutpointIndexOverflowAndMalformedOutputAddress() {
        val tooLargeIndex = V31SigningPreimage.Transaction(
            inputs = listOf(V31SigningPreimage.Input(V31SigningPreimage.Outpoint("4".repeat(64), 0x1_0000_0000L))),
            outputs = listOf(V31SigningPreimage.Output(1, "btc" + "a".repeat(64)))
        )
        val badAddress = V31SigningPreimage.Transaction(
            inputs = listOf(V31SigningPreimage.Input(V31SigningPreimage.Outpoint("5".repeat(64), 0))),
            outputs = listOf(V31SigningPreimage.Output(1, "BTC" + "a".repeat(64)))
        )
        assertThrows(IllegalArgumentException::class.java) { V31SigningPreimage.forInput(tooLargeIndex, 0) }
        assertThrows(IllegalArgumentException::class.java) { V31SigningPreimage.forInput(badAddress, 0) }
    }

    @Test fun computesTheExistingGoGoldenTransactionId() {
        val tx = V31SigningPreimage.Transaction(
            inputs = listOf(
                V31SigningPreimage.Input(
                    V31SigningPreimage.Outpoint("1".repeat(64), 1),
                    publicKey = "03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8",
                    signature = "c7c187907c37b641f6989f3367ec8e3e7b3c7b6bc72cd84bcd0bddbdf8d6ee5b829f0ac8987ac0ddd589611a5e2ebdaea53ec0aebd99cc9510a9bf89306dd609"
                )
            ),
            outputs = listOf(
                V31SigningPreimage.Output(
                    123456789,
                    "btc56475aa75463474c0285df5dbf2bcab73da651358839e9b77481b2eab107708c"
                )
            ),
            id = "must-be-blanked"
        )
        assertEquals(
            "ad42dc26ab9753054e3cb4ede0cd17075ea17e165cc9f1ee699d1ef5d3d6b89c",
            V31SigningPreimage.transactionId(tx)
        )
    }

}
