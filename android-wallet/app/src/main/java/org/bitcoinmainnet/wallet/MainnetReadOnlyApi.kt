package org.bitcoinmainnet.wallet

import org.json.JSONArray
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.net.URI
import java.io.ByteArrayOutputStream
import java.net.URLEncoder

/**
 * Read-only V31 Mainnet API. This class exposes GET requests only:
 * it has no transaction, signing, or broadcast method.
 */
class MainnetReadOnlyApi(baseUrl: String) {
    private val base: String

    init {
        val normalized = baseUrl.trim().trimEnd('/')
        val parsed = try {
            URI(normalized)
        } catch (error: Exception) {
            throw IllegalArgumentException("Invalid Mainnet node URL", error)
        }
        require(parsed.scheme.equals("https", ignoreCase = true) &&
            !parsed.host.isNullOrBlank() && parsed.userInfo == null &&
            (parsed.rawPath.isNullOrEmpty() || parsed.rawPath == "/") &&
            parsed.query == null && parsed.fragment == null) {
            "Mainnet node URL must be a clean HTTPS origin without credentials, path, query, or fragment"
        }
        base = normalized
    }

    private fun get(path: String): JSONObject {
        val connection = URL(base + path).openConnection() as HttpURLConnection
        connection.instanceFollowRedirects = false
        connection.requestMethod = "GET"
        connection.connectTimeout = 10_000
        connection.readTimeout = 15_000
        connection.setRequestProperty("Accept", "application/json")
        connection.setRequestProperty("Cache-Control", "no-store")
        return try {
            val code = connection.responseCode
            if (code !in 200..299) {
                connection.errorStream?.close()
                throw IllegalStateException("Mainnet API route ${path.substringBefore('?')} returned HTTP $code")
            }
            val contentType = connection.contentType.orEmpty()
            if (!contentType.lowercase().startsWith("application/json")) {
                throw IllegalStateException("Mainnet API did not return JSON")
            }
            val stream = connection.inputStream
            val body = stream.use { input ->
                val output = ByteArrayOutputStream()
                val buffer = ByteArray(8 * 1024)
                var total = 0
                while (true) {
                    val count = input.read(buffer)
                    if (count < 0) break
                    total += count
                    if (total > MAX_RESPONSE_BYTES) {
                        throw IllegalStateException("Mainnet API response exceeds the 8 MiB safety limit")
                    }
                    output.write(buffer, 0, count)
                }
                output.toByteArray().toString(Charsets.UTF_8)
            }
            JSONObject(body)
        } finally {
            connection.disconnect()
        }
    }

    fun readWallet(address: String): WalletSnapshot {
        require(address.matches(Regex("^btc[0-9a-f]{64}$"))) { "Invalid V31 Mainnet address" }
        val identity = get("/api/v1/network/identity")
        validateIdentity(identity)
        val encoded = URLEncoder.encode(address, "UTF-8")
        val balance = get("/api/v1/wallet/balance?address=$encoded")
        val history = get("/api/v1/wallet/history?address=$encoded")
        validateWalletPayloads(balance, history, address)
        return WalletSnapshot(identity, balance, history)
    }

    internal fun validateIdentity(identity: JSONObject) {
        require(identity.optString("chain_id") == "btc-mainnet-v10" &&
            identity.optString("symbol") == "BTC" &&
            identity.optInt("decimals", -1) == 8 &&
            identity.optString("proof_of_work") == "double_sha256") {
            "Connected node identity does not match the V31 Bitcoin Mainnet profile"
        }
        require(identity.optString("network_status") == "mainnet_active") {
            "Node has not passed live Mainnet readiness checks"
        }
        require(identity.optString("genesis_hash").equals(EXPECTED_V31_GENESIS_HASH, ignoreCase = true) &&
            identity.optInt("active_peer_count") >= 1 &&
            identity.optInt("synchronized_peer_count") >= 1) {
            "Node genesis or synchronized peer evidence is incomplete"
        }
    }

    internal fun validateWalletPayloads(balance: JSONObject, history: JSONObject, address: String) {
        require(balance.optString("network_id") == "btc-mainnet-v10" &&
            history.optString("network_id") == "btc-mainnet-v10" &&
            balance.optString("address") == address &&
            history.optString("address") == address) {
            "Wallet response network or address identity mismatch"
        }
        val requiredAmounts = listOf(
            "confirmed_balance_satoshi",
            "projected_balance_satoshi",
            "spendable_balance_satoshi",
            "pending_spent_satoshi",
            "pending_received_satoshi",
            "height"
        )
        for (field in requiredAmounts) {
            val raw = balance.opt(field)
            require(raw is Number && raw.toLong() >= 0L) {
                "Wallet balance response is missing a valid non-negative $field"
            }
        }
        require(balance.opt("utxos") is JSONArray) {
            "Wallet balance response is missing the full UTXO array"
        }
        require(balance.opt("spendable_utxos") is JSONArray) {
            "Wallet balance response is missing the node-filtered spendable UTXO array"
        }
        val maturity = balance.opt("coinbase_maturity")
        require(maturity is Number && maturity.toLong() > 0L) {
            "Wallet balance response is missing a valid coinbase maturity"
        }
        require(history.opt("transactions") is JSONArray) {
            "Wallet history response is missing the transactions array"
        }
    }

    internal companion object {
        const val MAX_RESPONSE_BYTES = 8 * 1024 * 1024
        const val EXPECTED_V31_GENESIS_HASH = "bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31"
    }

    data class WalletSnapshot(
        val identity: JSONObject,
        val balance: JSONObject,
        val history: JSONObject
    )
}
