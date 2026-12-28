package org.bitcoinmainnet.wallet

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.security.MessageDigest

class BitcoinCoreMainnetRpcTest {
    @Test
    fun verifiesMainChainAndGenesisIdentity() {
        val methods = mutableListOf<String>()
        val rpc = BitcoinCoreMainnetRpc { request ->
            val json = JSONObject(request)
            val method = json.getString("method")
            methods += method
            val result: Any = when (method) {
                "getblockchaininfo" -> JSONObject()
                    .put("chain", "main")
                    .put("blocks", 900_000)
                    .put("bestblockhash", "a".repeat(64))
                "getblockhash" -> BitcoinCoreMainnetRpc.MAINNET_GENESIS_HASH
                else -> error("Unexpected method")
            }
            JSONObject().put("id", "android-mainnet-wallet").put("result", result).put("error", JSONObject.NULL).toString()
        }
        val status = rpc.verifyMainnet()
        assertEquals("main", status.chain)
        assertEquals(900_000L, status.height)
        assertEquals(listOf("getblockchaininfo", "getblockhash"), methods)
    }

    @Test
    fun rejectsNonMainnetNodeBeforeBroadcast() {
        var broadcastCalled = false
        val rpc = BitcoinCoreMainnetRpc { request ->
            val method = JSONObject(request).getString("method")
            if (method == "sendrawtransaction") broadcastCalled = true
            val result: Any = if (method == "getblockchaininfo") JSONObject()
                .put("chain", "test")
                .put("blocks", 1)
                .put("bestblockhash", "b".repeat(64))
            else JSONObject.NULL
            JSONObject().put("id", "android-mainnet-wallet").put("result", result).put("error", JSONObject.NULL).toString()
        }
        var rejected = false
        try { rpc.verifyMainnet() } catch (_: IllegalArgumentException) { rejected = true }
        assertTrue(rejected)
        assertFalse(broadcastCalled)
    }

    @Test
    fun reportsMempoolTransactionAsPendingWithZeroConfirmations() {
        val methods = mutableListOf<String>()
        val txid = "d".repeat(64)
        val rpc = BitcoinCoreMainnetRpc { request ->
            val json = JSONObject(request)
            methods += json.getString("method")
            JSONObject().put("id", "android-mainnet-wallet")
                .put("result", JSONObject().put("vsize", 140))
                .put("error", JSONObject.NULL).toString()
        }

        val status = rpc.transactionStatus(txid)

        assertEquals("pending", status.status)
        assertEquals(0L, status.confirmations)
        assertEquals(null, status.blockHeight)
        assertEquals(null, status.blockHash)
        assertEquals(listOf("getmempoolentry"), methods)
    }

    @Test
    fun doesNotTreatNonNotFoundRpcErrorAsMempoolAbsence() {
        val methods = mutableListOf<String>()
        val rpc = BitcoinCoreMainnetRpc { request ->
            val method = JSONObject(request).getString("method")
            methods += method
            JSONObject().put("id", "android-mainnet-wallet")
                .put("result", JSONObject.NULL)
                .put("error", JSONObject().put("code", -28).put("message", "Loading block index"))
                .toString()
        }
        var rejected = false
        try {
            rpc.transactionStatus("d".repeat(64))
        } catch (_: IllegalArgumentException) {
            rejected = true
        }
        assertTrue(rejected)
        assertEquals(listOf("getmempoolentry"), methods)
    }

    @Test
    fun reportsConfirmedTransactionOnlyWithBlockHeightAndConfirmations() {
        val txid = "e".repeat(64)
        val blockHash = "f".repeat(64)
        val methods = mutableListOf<String>()
        val rpc = BitcoinCoreMainnetRpc { request ->
            val json = JSONObject(request)
            val method = json.getString("method")
            methods += method
            when (method) {
                "getmempoolentry" -> JSONObject().put("id", "android-mainnet-wallet")
                    .put("result", JSONObject.NULL)
                    .put("error", JSONObject().put("code", -5).put("message", "Transaction not in mempool"))
                    .toString()
                "getrawtransaction" -> JSONObject().put("id", "android-mainnet-wallet")
                    .put("result", JSONObject().put("confirmations", 8).put("blockhash", blockHash))
                    .put("error", JSONObject.NULL).toString()
                "getblockheader" -> JSONObject().put("id", "android-mainnet-wallet")
                    .put("result", JSONObject().put("height", 899_993))
                    .put("error", JSONObject.NULL).toString()
                else -> error("Unexpected RPC method: $method")
            }
        }

        val status = rpc.transactionStatus(txid)

        assertEquals("confirmed", status.status)
        assertEquals(8L, status.confirmations)
        assertEquals(899_993L, status.blockHeight)
        assertEquals(blockHash, status.blockHash)
        assertEquals(listOf("getmempoolentry", "getrawtransaction", "getblockheader"), methods)
    }

    @Test
    fun rejectsMalformedTxidBeforeCallingNode() {
        var called = false
        val rpc = BitcoinCoreMainnetRpc {
            called = true
            error("RPC must not be called for malformed TXID")
        }
        var rejected = false
        try { rpc.transactionStatus("not-a-txid") }
        catch (_: IllegalArgumentException) { rejected = true }
        assertTrue(rejected)
        assertFalse(called)
    }

    @Test
    fun convertsBitcoinCoreFeeRateToSatPerVbyte() {
        var requestedTarget = -1
        val rpc = BitcoinCoreMainnetRpc { request ->
            val json = JSONObject(request)
            assertEquals("estimatesmartfee", json.getString("method"))
            requestedTarget = json.getJSONArray("params").getInt(0)
            JSONObject().put("id", "android-mainnet-wallet")
                .put("result", JSONObject().put("feerate", 0.00012).put("blocks", 6))
                .put("error", JSONObject.NULL).toString()
        }

        val estimate = rpc.estimateSmartFee(6)

        assertEquals(6, requestedTarget)
        assertEquals(12.0, estimate.satPerVByte, 0.000001)
        assertEquals(0.00012, estimate.btcPerKvB, 0.000000001)
        assertEquals(6, estimate.estimatedBlocks)
    }

    @Test
    fun rejectsFeeEstimateWhenNodeReturnsNoUsableRate() {
        val rpc = BitcoinCoreMainnetRpc { request ->
            JSONObject().put("id", "android-mainnet-wallet")
                .put("result", JSONObject().put("errors", org.json.JSONArray().put("insufficient data")))
                .put("error", JSONObject.NULL).toString()
        }
        var rejected = false
        try { rpc.estimateSmartFee() } catch (_: IllegalArgumentException) { rejected = true }
        assertTrue(rejected)
    }

    @Test
    fun rejectsFeeTargetOutsideBitcoinCoreRangeBeforeCallingNode() {
        var called = false
        val rpc = BitcoinCoreMainnetRpc {
            called = true
            error("RPC must not be called for invalid fee target")
        }
        var rejected = false
        try { rpc.estimateSmartFee(0) } catch (_: IllegalArgumentException) { rejected = true }
        assertTrue(rejected)
        assertFalse(called)
    }

    @Test
    fun broadcastsOnlyHexAndChecksNodeTxidAgainstRawBytes() {
        val raw = "01000000" + "01" + "00".repeat(32) + "ffffffff" + "00" + "ffffffff" + "01" + "0100000000000000" + "00" + "00000000"
        val expected = txid(raw)
        var seenMethod = ""
        val rpc = BitcoinCoreMainnetRpc { request ->
            val json = JSONObject(request)
            seenMethod = json.getString("method")
            val result: Any = when (seenMethod) {
                "getblockchaininfo" -> JSONObject().put("chain", "main").put("blocks", 900_000).put("bestblockhash", "a".repeat(64))
                "getblockhash" -> BitcoinCoreMainnetRpc.MAINNET_GENESIS_HASH
                "sendrawtransaction" -> {
                    assertEquals(raw, json.getJSONArray("params").getString(0))
                    expected
                }
                else -> error("Unexpected RPC method: $seenMethod")
            }
            JSONObject().put("id", "android-mainnet-wallet").put("result", result).put("error", JSONObject.NULL).toString()
        }
        val result = rpc.broadcastSignedTransaction(raw)
        assertEquals("sendrawtransaction", seenMethod)
        assertEquals(expected, result.txid)
        assertEquals("accepted_by_bitcoin_core", result.status)
    }

    @Test
    fun rejectsNonMainnetNodeAtBroadcastBoundaryWithoutCallingSendRawTransaction() {
        val methods = mutableListOf<String>()
        val rpc = BitcoinCoreMainnetRpc { request ->
            val method = JSONObject(request).getString("method")
            methods += method
            val result: Any = when (method) {
                "getblockchaininfo" -> JSONObject().put("chain", "test").put("blocks", 1).put("bestblockhash", "b".repeat(64))
                else -> JSONObject.NULL
            }
            JSONObject().put("id", "android-mainnet-wallet").put("result", result).put("error", JSONObject.NULL).toString()
        }
        val raw = "01000000" + "01" + "00".repeat(32) + "ffffffff" + "00" + "ffffffff" + "01" + "0100000000000000" + "00" + "00000000"
        var rejected = false
        try {
            rpc.broadcastSignedTransaction(raw)
        } catch (_: IllegalArgumentException) {
            rejected = true
        }
        assertTrue("Broadcast must reject a non-Mainnet node", rejected)
        assertEquals(listOf("getblockchaininfo"), methods)
        assertFalse(methods.contains("sendrawtransaction"))
    }

    @Test
    fun rejectsMalformedRawTransactionWithoutCallingNode() {
        var called = false
        val rpc = BitcoinCoreMainnetRpc {
            called = true
            error("RPC must not be called for malformed transaction bytes")
        }
        var rejected = false
        try { rpc.broadcastSignedTransaction("not-hex") } catch (_: IllegalArgumentException) { rejected = true }
        assertTrue(rejected)
        assertFalse(called)
    }

    @Test
    fun rejectsHexThatIsNotACompleteBitcoinTransactionBeforeCallingNode() {
        var called = false
        val rpc = BitcoinCoreMainnetRpc {
            called = true
            error("RPC must not be called for structurally malformed transaction")
        }
        var rejected = false
        try {
            rpc.broadcastSignedTransaction("01000000000000000000")
        } catch (_: IllegalArgumentException) {
            rejected = true
        }
        assertTrue(rejected)
        assertFalse(called)
    }

    @Test
    fun rejectsNodeTxidMismatch() {
        val rpc = BitcoinCoreMainnetRpc { request ->
            val method = JSONObject(request).getString("method")
            val result: Any = when (method) {
                "getblockchaininfo" -> JSONObject().put("chain", "main").put("blocks", 900_000).put("bestblockhash", "a".repeat(64))
                "getblockhash" -> BitcoinCoreMainnetRpc.MAINNET_GENESIS_HASH
                "sendrawtransaction" -> "0".repeat(64)
                else -> error("Unexpected RPC method: $method")
            }
            JSONObject().put("id", "android-mainnet-wallet").put("result", result).put("error", JSONObject.NULL).toString()
        }
        var rejected = false
        val validStructure = "01000000" + "01" + "00".repeat(32) + "ffffffff" + "00" + "ffffffff" + "01" + "0100000000000000" + "00" + "00000000"
        try { rpc.broadcastSignedTransaction(validStructure) }
        catch (_: IllegalArgumentException) { rejected = true }
        assertTrue(rejected)
    }

    @Test
    fun parsesMainnetUtxosUsingExactSatoshiAmountsAndCoinbaseMaturity() {
        val address = "1BoatSLRHtKNngkdXEeobR76b53LETtpyT"
        var requestedMethod = ""
        val rpc = BitcoinCoreMainnetRpc { request ->
            val json = JSONObject(request)
            requestedMethod = json.getString("method")
            assertEquals(4, json.getJSONArray("params").length())
            val outputs = org.json.JSONArray()
                .put(JSONObject()
                    .put("txid", "a".repeat(64)).put("vout", 2)
                    .put("amount", 0.00123456).put("confirmations", 12)
                    .put("address", address).put("scriptPubKey", "0014" + "11".repeat(20))
                    .put("spendable", true).put("solvable", true).put("safe", true)
                    .put("coinbase", false))
                .put(JSONObject()
                    .put("txid", "b".repeat(64)).put("vout", 0)
                    .put("amount", 0.5).put("confirmations", 99)
                    .put("address", address).put("scriptPubKey", "0014" + "22".repeat(20))
                    .put("spendable", true).put("solvable", true).put("safe", true)
                    .put("coinbase", true))
            JSONObject().put("id", "android-mainnet-wallet")
                .put("result", outputs).put("error", JSONObject.NULL).toString()
        }

        val outputs = rpc.listUnspent(listOf(address))

        assertEquals("listunspent", requestedMethod)
        assertEquals(123456L, outputs[0].satoshis)
        assertTrue(outputs[0].eligibleForSelection())
        assertFalse(outputs[1].eligibleForSelection())
    }

    @Test
    fun rejectsUtxoOutsideRequestedAddressSetBeforeReturningIt() {
        val requested = "1BoatSLRHtKNngkdXEeobR76b53LETtpyT"
        val other = "1BitcoinEaterAddressDontSendf59kuE"
        val rpc = BitcoinCoreMainnetRpc { _ ->
            val outputs = org.json.JSONArray().put(JSONObject()
                .put("txid", "c".repeat(64)).put("vout", 0).put("amount", 0.1)
                .put("confirmations", 10).put("address", other)
                .put("scriptPubKey", "51").put("spendable", true)
                .put("solvable", true).put("safe", true))
            JSONObject().put("id", "android-mainnet-wallet")
                .put("result", outputs).put("error", JSONObject.NULL).toString()
        }
        var rejected = false
        try { rpc.listUnspent(listOf(requested)) }
        catch (_: IllegalArgumentException) { rejected = true }
        assertTrue(rejected)
    }

    @Test
    fun rejectsMalformedUtxoAmountsAndOutpoints() {
        val address = "1BoatSLRHtKNngkdXEeobR76b53LETtpyT"
        val badItems = listOf(
            JSONObject().put("txid", "z".repeat(64)).put("vout", 0).put("amount", 0.1)
                .put("confirmations", 1).put("address", address).put("scriptPubKey", "51")
                .put("spendable", true).put("solvable", true).put("safe", true),
            JSONObject().put("txid", "d".repeat(64)).put("vout", 0).put("amount", -0.1)
                .put("confirmations", 1).put("address", address).put("scriptPubKey", "51")
                .put("spendable", true).put("solvable", true).put("safe", true),
            JSONObject().put("txid", "e".repeat(64)).put("vout", 0).put("amount", 0.1)
                .put("confirmations", -1).put("address", address).put("scriptPubKey", "51")
                .put("spendable", true).put("solvable", true).put("safe", true)
        )
        for (bad in badItems) {
            val rpc = BitcoinCoreMainnetRpc { _ ->
                JSONObject().put("id", "android-mainnet-wallet")
                    .put("result", org.json.JSONArray().put(bad))
                    .put("error", JSONObject.NULL).toString()
            }
            var rejected = false
            try { rpc.listUnspent(listOf(address)) }
            catch (_: IllegalArgumentException) { rejected = true }
            assertTrue(rejected)
        }
    }

    @Test
    fun unsafeOrNonSpendableUtxosAreNeverEligibleForSelection() {
        val address = "1BoatSLRHtKNngkdXEeobR76b53LETtpyT"
        val rpc = BitcoinCoreMainnetRpc { _ ->
            val outputs = org.json.JSONArray()
                .put(JSONObject().put("txid", "f".repeat(64)).put("vout", 0).put("amount", 0.1)
                    .put("confirmations", 20).put("address", address).put("scriptPubKey", "51")
                    .put("spendable", false).put("solvable", true).put("safe", true))
                .put(JSONObject().put("txid", "1".repeat(64)).put("vout", 1).put("amount", 0.2)
                    .put("confirmations", 20).put("address", address).put("scriptPubKey", "51")
                    .put("spendable", true).put("solvable", true).put("safe", false))
            JSONObject().put("id", "android-mainnet-wallet")
                .put("result", outputs).put("error", JSONObject.NULL).toString()
        }
        val outputs = rpc.listUnspent(listOf(address))
        assertFalse(outputs[0].eligibleForSelection())
        assertFalse(outputs[1].eligibleForSelection())
    }

    @Test
    fun rejectsInvalidOrDuplicateAddressesBeforeUtxoRpc() {
        var called = false
        val rpc = BitcoinCoreMainnetRpc {
            called = true
            error("RPC must not run for invalid address set")
        }
        for (addresses in listOf(listOf("not-an-address"), listOf(
            "1BoatSLRHtKNngkdXEeobR76b53LETtpyT", "1BoatSLRHtKNngkdXEeobR76b53LETtpyT"
        ))) {
            var rejected = false
            try { rpc.listUnspent(addresses) }
            catch (_: IllegalArgumentException) { rejected = true }
            assertTrue(rejected)
        }
        assertFalse(called)
    }

    private fun txid(rawHex: String): String {
        val bytes = ByteArray(rawHex.length / 2) { i -> rawHex.substring(i * 2, i * 2 + 2).toInt(16).toByte() }
        val digest = MessageDigest.getInstance("SHA-256")
        return digest.digest(digest.digest(bytes)).reversedArray().joinToString("") { "%02x".format(it) }
    }
}
