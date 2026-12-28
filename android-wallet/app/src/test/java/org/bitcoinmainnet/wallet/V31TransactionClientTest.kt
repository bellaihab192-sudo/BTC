package org.bitcoinmainnet.wallet

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class V31TransactionClientTest {
    private val sender = "btc" + "1".repeat(64)
    private val recipient = "btc" + "2".repeat(64)
    private val publicKey = "b".repeat(64)
    private val previousTxid = "a".repeat(64)

    private fun balance(value: Long = 1_000L): JSONObject =
        JSONObject()
            .put("height", 200)
            .put("coinbase_maturity", 100)
            .put("spendable_utxos", JSONArray().put(
                JSONObject()
                    .put("outpoint", JSONObject().put("txid", previousTxid).put("index", 0))
                    .put("output", JSONObject().put("value", value).put("address", sender))
            ))

    @Test
    fun canonicalSigningBytesAndTxIdMatchV31GoEncoding() {
        var signedPreimage = ""
        val client = V31TransactionClient("https://node.example") { bytes ->
            signedPreimage = String(bytes, Charsets.UTF_8)
            ByteArray(64) { 0x11 }
        }

        val review = client.build(balance(), sender, publicKey, recipient, "0.00000500", 0L)
        assertEquals("", signedPreimage)
        assertEquals("", review.txid)
        val signedReview = client.sign(review)

        val expectedPreimage =
            "{\"tx\":{\"inputs\":[{\"previous\":{\"txid\":\"$previousTxid\",\"index\":0},\"public_key\":\"$publicKey\",\"signature\":\"\"}]," +
            "\"outputs\":[{\"value\":500,\"address\":\"$recipient\"},{\"value\":500,\"address\":\"$sender\"}],\"id\":\"\"},\"input\":0}"
        assertEquals(expectedPreimage, signedPreimage)
        assertEquals("c4756ff50282e307369e9113111c196d2e964fcd63a5753940e43b41bc21ddb1", signedReview.txid)
        assertEquals(signedReview.txid, signedReview.transaction.getString("id"))
        assertEquals(500L, signedReview.amountSatoshi)
        assertEquals(500L, signedReview.changeSatoshi)
    }


    @Test
    fun signingIsDeferredUntilReviewConfirmationAndCannotBeRepeated() {
        var signingCalls = 0
        val client = V31TransactionClient("https://node.example") {
            signingCalls += 1
            ByteArray(64) { 0x11 }
        }

        val review = client.build(balance(), sender, publicKey, recipient, "0.00000500")
        assertEquals(0, signingCalls)
        assertEquals("", review.txid)

        val signed = client.sign(review)
        assertEquals(1, signingCalls)
        assertTrue(signed.txid.matches(Regex("^[0-9a-f]{64}$")))

        var rejected = false
        try {
            client.sign(signed)
        } catch (_: IllegalArgumentException) {
            rejected = true
        }
        assertTrue(rejected)
        assertEquals(1, signingCalls)
    }

    @Test
    fun rejectsMoreThanEightDecimalPlaces() {
        val client = V31TransactionClient("https://node.example") { ByteArray(64) }
        var rejected = false
        try {
            client.build(balance(), sender, publicKey, recipient, "0.000000001")
        } catch (_: ArithmeticException) {
            rejected = true
        }
        assertTrue(rejected)
    }

    @Test
    fun rejectsNonV31RecipientAddress() {
        val client = V31TransactionClient("https://node.example") { ByteArray(64) }
        var rejected = false
        try {
            client.build(balance(), sender, publicKey, "0x1234", "0.00000500")
        } catch (_: IllegalArgumentException) {
            rejected = true
        }
        assertTrue(rejected)
    }

    @Test
    fun rejectsBitcoinCoreSegwitAddressesInsteadOfRoutingThemThroughV31() {
        val client = V31TransactionClient("https://node.example") { ByteArray(64) }
        for (externalBitcoinAddress in listOf(
            "bc1qxy2kgdygjrsqtzq2n0yrf2493p83kkfjhx0wlh",
            "bc1p5cyxnuxmeuwuvkwfem96lly7l8q4z9"
        )) {
            var rejected = false
            try {
                client.build(balance(), sender, publicKey, externalBitcoinAddress, "0.00000500")
            } catch (_: IllegalArgumentException) {
                rejected = true
            }
            assertTrue("External Bitcoin Core SegWit address must never enter the V31 transaction path", rejected)
        }
    }

    @Test
    fun refusesToFallBackToFullUtxoSetWhenSpendableSetMissing() {
        val client = V31TransactionClient("https://node.example") { ByteArray(64) }
        val payload = JSONObject().put("utxos", balance().getJSONArray("spendable_utxos"))
        var rejected = false
        try {
            client.build(payload, sender, publicKey, recipient, "0.00000500")
        } catch (_: IllegalStateException) {
            rejected = true
        }
        assertTrue(rejected)
    }

    @Test
    fun skipsImmatureCoinbaseEvenIfNodeIncludesItInSpendableArray() {
        val immatureId = "c".repeat(64)
        val payload = balance().put("spendable_utxos", JSONArray()
            .put(JSONObject()
                .put("outpoint", JSONObject().put("txid", immatureId).put("index", 0))
                .put("output", JSONObject().put("value", 1_000).put("address", sender))
                .put("coinbase", true)
                .put("height", 150))
            .put(JSONObject()
                .put("outpoint", JSONObject().put("txid", previousTxid).put("index", 0))
                .put("output", JSONObject().put("value", 1_000).put("address", sender))
                .put("coinbase", false)
                .put("height", 10)))
        var preimage = ""
        val client = V31TransactionClient("https://node.example") { bytes ->
            preimage = String(bytes, Charsets.UTF_8)
            ByteArray(64) { 0x11 }
        }

        val review = client.build(payload, sender, publicKey, recipient, "0.00000500")
        assertEquals("", preimage)
        client.sign(review)

        assertTrue(preimage.contains(previousTxid))
        assertTrue(!preimage.contains(immatureId))
    }

    @Test
    fun rejectsInsufficientSpendableFunds() {
        val client = V31TransactionClient("https://node.example") { ByteArray(64) }
        var rejected = false
        try {
            client.build(balance(499L), sender, publicKey, recipient, "0.00000500")
        } catch (_: IllegalArgumentException) {
            rejected = true
        }
        assertTrue(rejected)
    }

    @Test
    fun rejectsBitcoinCoreMainnetBase58AddressesInsteadOfRoutingThemThroughV31() {
        val client = V31TransactionClient("https://node.example") { ByteArray(64) }
        for (externalBitcoinAddress in listOf(
            "1BoatSLRHtKNngkdXEeobR76b53LETtpyT",
            "3J98t1WpEZ73CNmQviecrnyiWrnqRhWNLy"
        )) {
            var rejected = false
            try {
                client.build(balance(), sender, publicKey, externalBitcoinAddress, "0.00000500")
            } catch (_: IllegalArgumentException) {
                rejected = true
            }
            assertTrue("External Bitcoin Core address must never enter the V31 transaction path", rejected)
        }
    }


}
