package org.bitcoinmainnet.wallet

import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder

/**
 * Read-only V31 Mainnet API. This class exposes GET requests only:
 * it has no transaction, signing, or broadcast method.
 */
class MainnetReadOnlyApi(baseUrl: String) {
    private val base: String

    init {
        val normalized = baseUrl.trim().trimEnd('/')
        require(normalized.startsWith("https://")) {
            "Mainnet wallet API requires HTTPS"
        }
        require(!normalized.contains("@")) { "Credentials in API URLs are not allowed" }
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
            val stream = if (code in 200..299) connection.inputStream else connection.errorStream
            val body = stream?.bufferedReader(Charsets.UTF_8)?.use { it.readText() }.orEmpty()
            if (code !in 200..299) throw IllegalStateException("Mainnet API returned HTTP $code")
            JSONObject(body)
        } finally {
            connection.disconnect()
        }
    }

    fun readWallet(address: String): WalletSnapshot {
        require(address.matches(Regex("^btc[0-9a-f]{64}$"))) { "Invalid V31 Mainnet address" }
        val identity = get("/api/v1/network/identity")
        require(identity.optString("chain_id") == "btc-mainnet-v10") {
            "Connected node is not the expected V31 Mainnet"
        }
        require(identity.optString("network_status") == "mainnet_active" &&
            identity.optString("genesis_hash").isNotBlank()) {
            "Node has not passed live Mainnet identity and peer-readiness checks"
        }
        val encoded = URLEncoder.encode(address, "UTF-8")
        val balance = get("/api/v1/wallet/balance?address=$encoded")
        val history = get("/api/v1/wallet/history?address=$encoded")
        require(balance.optString("network_id") == "btc-mainnet-v10" &&
            history.optString("network_id") == "btc-mainnet-v10" &&
            balance.optString("address") == address &&
            history.optString("address") == address) {
            "Wallet response network or address identity mismatch"
        }
        return WalletSnapshot(identity, balance, history)
    }

    data class WalletSnapshot(
        val identity: JSONObject,
        val balance: JSONObject,
        val history: JSONObject
    )
}
