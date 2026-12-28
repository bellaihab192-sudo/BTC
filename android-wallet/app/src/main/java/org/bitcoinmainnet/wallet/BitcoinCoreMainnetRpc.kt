package org.bitcoinmainnet.wallet

import org.json.JSONObject
import java.security.MessageDigest
import java.util.Locale

/**
 * Bitcoin Core Mainnet RPC protocol boundary.
 *
 * The transport must be configured by the application for the user's trusted
 * Bitcoin Core node over an authenticated private/HTTPS channel. This class
 * never receives private keys and only broadcasts an already-signed raw tx.
 */
internal class BitcoinCoreMainnetRpc(
    private val transport: RpcTransport
) {
    fun verifyMainnet(): NodeStatus {
        val result = call("getblockchaininfo", emptyList())
        val chain = result.optString("chain")
        require(chain == "main") { "Selected Bitcoin Core node is not on Bitcoin Mainnet" }
        val blocks = result.optLong("blocks", -1L)
        val bestBlockHash = result.optString("bestblockhash")
        require(blocks >= 0 && bestBlockHash.matches(Regex("^[0-9a-f]{64}$"))) {
            "Bitcoin Core returned incomplete chain status"
        }
        val genesisHash = call("getblockhash", listOf(0))
        require(genesisHash == MAINNET_GENESIS_HASH) {
            "Bitcoin Core genesis hash does not match Bitcoin Mainnet"
        }
        return NodeStatus(chain, blocks, bestBlockHash)
    }

    /**
     * Looks up a TXID without treating a node's mempool acceptance as confirmation.
     * Confirmed status is returned only with a positive confirmation count and block height.
     */
    fun transactionStatus(txid: String): TransactionStatus {
        require(txid.matches(Regex("^[0-9a-fA-F]{64}$"))) { "Bitcoin TXID is malformed" }
        val normalized = txid.lowercase(Locale.ROOT)
        try {
            call("getmempoolentry", listOf(normalized))
            return TransactionStatus(normalized, "pending", 0L, null, null)
        } catch (error: RpcException) {
            // Bitcoin Core RPC error -5 means this transaction is not in this mempool.
            // Transport/protocol/other RPC failures must not be mistaken for absence.
            if (error.code != -5) throw error
        }
        val transaction = JSONObject(call("getrawtransaction", listOf(normalized, true)))
        val confirmations = transaction.optLong("confirmations", 0L)
        val blockHash = transaction.optString("blockhash")
        require(confirmations > 0L && blockHash.matches(Regex("^[0-9a-f]{64}$"))) {
            "Bitcoin Core has not reported this transaction as confirmed"
        }
        val header = JSONObject(call("getblockheader", listOf(blockHash, true)))
        val blockHeight = header.optLong("height", -1L)
        require(blockHeight >= 0L) { "Bitcoin Core returned no confirmed block height" }
        return TransactionStatus(normalized, "confirmed", confirmations, blockHeight, blockHash)
    }

    /**
     * Requests a Mainnet fee estimate from Bitcoin Core.
     * Bitcoin Core reports BTC/kvB; the wallet receives sat/vB.
     * No fallback fee is invented when the node cannot estimate.
     */
    fun estimateSmartFee(targetBlocks: Int = 6): FeeEstimate {
        require(targetBlocks in 1..1008) { "Fee estimate target must be between 1 and 1008 blocks" }
        val result = JSONObject(call("estimatesmartfee", listOf(targetBlocks)))
        val errors = result.optJSONArray("errors")
        require(errors == null || errors.length() == 0) {
            "Bitcoin Core could not estimate a fee: ${errors?.opt(0) ?: "unknown error"}"
        }
        val btcPerKvB = result.optDouble("feerate", Double.NaN)
        require(btcPerKvB.isFinite() && btcPerKvB > 0.0) {
            "Bitcoin Core returned no usable fee estimate"
        }
        val satPerVByte = btcPerKvB * 100_000.0
        require(satPerVByte.isFinite() && satPerVByte > 0.0) {
            "Bitcoin Core fee estimate is outside the supported range"
        }
        val blocks = result.optInt("blocks", -1)
        require(blocks in 1..1008) { "Bitcoin Core returned an invalid fee target" }
        return FeeEstimate(satPerVByte, btcPerKvB, blocks)
    }

    /**
     * Broadcasts only canonical hex bytes supplied by the local signer.
     * A node-returned txid must match the locally calculated Bitcoin txid.
     */
    fun broadcastSignedTransaction(rawTransactionHex: String): BroadcastResult {
        require(rawTransactionHex.isNotEmpty() &&
            rawTransactionHex.length <= MAX_RAW_TRANSACTION_HEX &&
            rawTransactionHex.length % 2 == 0 &&
            rawTransactionHex.matches(Regex("^[0-9a-fA-F]+$"))) {
            "Signed Bitcoin transaction hex is malformed or too large"
        }
        val raw = hexToBytes(rawTransactionHex)
        try {
            BitcoinCoreTransactionFormat.requireWellFormed(raw)
            val expectedTxid = bitcoinTxid(raw)
            val returnedTxid = call("sendrawtransaction", listOf(rawTransactionHex.lowercase(Locale.ROOT)))
            require(returnedTxid == expectedTxid) {
                "Bitcoin Core returned a transaction ID that does not match the signed bytes"
            }
            return BroadcastResult(expectedTxid, "accepted_by_bitcoin_core")
        } finally {
            raw.fill(0)
        }
    }

    private fun call(method: String, params: List<Any>): String {
        val request = JSONObject()
            .put("jsonrpc", "1.0")
            .put("id", "android-mainnet-wallet")
            .put("method", method)
            .put("params", org.json.JSONArray(params))
        val response = JSONObject(transport.execute(request.toString()))
        require(response.optString("id") == "android-mainnet-wallet") {
            "Bitcoin Core RPC response identifier mismatch"
        }
        val error = response.opt("error")
        if (error != null && error != JSONObject.NULL) {
            val rpcError = error as? JSONObject
            throw RpcException(
                rpcError?.optInt("code", Int.MIN_VALUE) ?: Int.MIN_VALUE,
                "Bitcoin Core RPC error: ${error.toString().take(240)}"
            )
        }
        val result = response.opt("result")
        require(result != null && result != JSONObject.NULL) {
            "Bitcoin Core RPC returned an empty result"
        }
        return when (result) {
            is JSONObject -> result.toString()
            else -> result.toString()
        }.let { encoded ->
            if (method == "getblockchaininfo") encoded else {
                if (result is JSONObject) encoded else encoded.trim('"')
            }
        }
    }

    private fun hexToBytes(hex: String): ByteArray =
        ByteArray(hex.length / 2) { index ->
            hex.substring(index * 2, index * 2 + 2).toInt(16).toByte()
        }

    private fun bitcoinTxid(raw: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256")
        val first = digest.digest(raw)
        val second = digest.digest(first)
        return second.reversedArray().joinToString("") { "%02x".format(it) }
    }

    private class RpcException(val code: Int, message: String) : IllegalArgumentException(message)

    internal fun interface RpcTransport {
        /** Sends one JSON-RPC request to the configured Bitcoin Core node. */
        fun execute(requestJson: String): String
    }

    data class NodeStatus(val chain: String, val height: Long, val bestBlockHash: String)
    data class FeeEstimate(val satPerVByte: Double, val btcPerKvB: Double, val estimatedBlocks: Int)
    data class BroadcastResult(val txid: String, val status: String)
    data class TransactionStatus(
        val txid: String,
        val status: String,
        val confirmations: Long,
        val blockHeight: Long?,
        val blockHash: String?
    )

    companion object {
        const val MAINNET_GENESIS_HASH = "000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f"
        private const val MAX_RAW_TRANSACTION_HEX = 800_000
    }
}
