package org.bitcoinmainnet.wallet

import org.json.JSONObject
import org.json.JSONArray
import java.math.BigDecimal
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
        val result = JSONObject(call("getblockchaininfo", emptyList()))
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
     * Reads wallet-owned Mainnet UTXOs from the selected Bitcoin Core wallet.
     *
     * This RPC requires a loaded Bitcoin Core wallet with the supplied addresses
     * in its wallet scope. It is read-only: it does not select inputs, sign, or spend.
     * Unsafe, watch-only/non-solvable, and immature coinbase outputs are retained
     * in the result for explanation but are never marked eligible for selection.
     */
    fun listUnspent(
        addresses: List<String>,
        minimumConfirmations: Int = 1,
        includeUnsafe: Boolean = false
    ): List<UnspentOutput> {
        require(addresses.isNotEmpty() && addresses.size <= 1000) {
            "One to 1000 Bitcoin Mainnet addresses are required"
        }
        require(addresses.distinct().size == addresses.size) { "Duplicate Bitcoin addresses are not allowed" }
        addresses.forEach { MainnetDestinationValidator.requireValid(MainnetDestinationValidator.Network.BITCOIN_CORE, it) }
        require(minimumConfirmations in 0..100_000_000) {
            "Minimum confirmations are outside the supported range"
        }

        val response = JSONArray(call("listunspent", listOf(
            minimumConfirmations,
            9_999_999,
            addresses,
            includeUnsafe
        )))
        require(response.length() <= MAX_UTXOS) { "Bitcoin Core returned too many UTXOs" }

        return List(response.length()) { index ->
            val item = response.getJSONObject(index)
            val txid = item.optString("txid")
            val vout = item.optLong("vout", -1L)
            val amountValue = item.opt("amount")
            require(txid.matches(Regex("^[0-9a-fA-F]{64}$")) && vout in 0..0xffff_ffffL) {
                "Bitcoin Core returned an invalid UTXO outpoint"
            }
            require(amountValue is Number || amountValue is String) {
                "Bitcoin Core returned a missing UTXO amount"
            }
            val amountBtc = BigDecimal(amountValue.toString())
            val satoshis = try {
                amountBtc.movePointRight(8).longValueExact()
            } catch (_: ArithmeticException) {
                throw IllegalArgumentException("Bitcoin Core returned an amount with invalid satoshi precision")
            }
            require(satoshis in 1..MAX_MONEY_SATOSHIS) {
                "Bitcoin Core returned an amount outside Bitcoin's monetary range"
            }

            val confirmations = item.optLong("confirmations", -1L)
            require(confirmations >= 0L) { "Bitcoin Core returned invalid UTXO confirmations" }
            val address = item.optString("address")
            val requestedAddress = addresses.any { requested ->
                requested == address ||
                    (requested.startsWith("bc1", ignoreCase = true) &&
                        address.startsWith("bc1", ignoreCase = true) &&
                        requested.equals(address, ignoreCase = true))
            }
            require(address.isNotBlank() && requestedAddress) {
                "Bitcoin Core returned a UTXO for an address outside the requested set"
            }
            require(confirmations >= minimumConfirmations.toLong()) {
                "Bitcoin Core returned a UTXO below the requested confirmation threshold"
            }
            val scriptPubKey = item.optString("scriptPubKey")
            require(scriptPubKey.isNotEmpty() && scriptPubKey.length % 2 == 0 &&
                scriptPubKey.matches(Regex("^[0-9a-fA-F]+$"))) {
                "Bitcoin Core returned an invalid UTXO scriptPubKey"
            }
            require(item.has("spendable") && item.has("solvable") && item.has("safe")) {
                "Bitcoin Core omitted UTXO spendability metadata"
            }
            val spendable = item.getBoolean("spendable")
            val solvable = item.getBoolean("solvable")
            val safe = item.getBoolean("safe")
            val coinbase = item.optBoolean("coinbase", false)
            UnspentOutput(
                txid.lowercase(Locale.ROOT), vout, satoshis, address, scriptPubKey.lowercase(Locale.ROOT),
                confirmations, spendable, solvable, safe, coinbase
            )
        }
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
            // Reject malformed bytes locally before making any network request.
            BitcoinCoreTransactionFormat.requireWellFormed(raw)
            // Enforce network identity at the actual broadcast boundary. A caller
            // cannot bypass Mainnet verification by skipping a separate preflight.
            verifyMainnet()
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
    data class UnspentOutput(
        val txid: String,
        val vout: Long,
        val satoshis: Long,
        val address: String,
        val scriptPubKey: String,
        val confirmations: Long,
        val spendable: Boolean,
        val solvable: Boolean,
        val safe: Boolean,
        val coinbase: Boolean
    ) {
        /** Coinbase outputs require 100 confirmations before they can be spent. */
        fun eligibleForSelection(): Boolean =
            spendable && solvable && safe && (!coinbase || confirmations >= COINBASE_MATURITY)
    }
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
        private const val MAX_UTXOS = 100_000
        private const val MAX_MONEY_SATOSHIS = 2_100_000_000_000_000L
        private const val COINBASE_MATURITY = 100L
    }
}
