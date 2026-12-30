package org.bitcoinmainnet.wallet

import org.json.JSONObject
import java.net.CookieManager
import java.net.CookiePolicy
import java.net.HttpURLConnection
import java.net.URI
import java.net.URL
import java.security.MessageDigest
import java.util.Locale
import java.util.UUID

/**
 * Native-wallet authenticated client for the official account API.
 *
 * The V31 Ed25519 key proves ownership of the user's platform account only.
 * It is never used as a Bitcoin Core private key and this client never signs
 * or broadcasts a Bitcoin transaction.
 */
internal class WalletSessionClient(
    baseUrl: String,
    private val signLoginMessage: (ByteArray) -> ByteArray,
    private val cookies: CookieManager = CookieManager(null, CookiePolicy.ACCEPT_ORIGINAL_SERVER)
) {
    private val base: String
    private val origin: URI

    init {
        val normalized = baseUrl.trim().trimEnd('/')
        val parsed = URI(normalized)
        require(parsed.scheme.equals("https", true) &&
            !parsed.host.isNullOrBlank() && parsed.userInfo == null &&
            (parsed.rawPath.isNullOrEmpty() || parsed.rawPath == "/") &&
            parsed.query == null && parsed.fragment == null) {
            "Official account API must be a clean HTTPS origin"
        }
        base = normalized
        origin = URI(normalized)
    }

    /** Authenticate using the existing V31 wallet key; no password or private key leaves the device. */
    fun login(address: String, publicKeyHex: String): JSONObject {
        require(address.matches(Regex("^btc[0-9a-f]{64}$")))
        require(publicKeyHex.matches(Regex("^[0-9a-f]{64}$")))
        val derived = "btc" + sha256(hexToBytes(publicKeyHex)).toHex()
        require(derived == address) { "V31 public key does not match the wallet address" }

        val challenge = post("/api/account/wallet-login/challenge",
            JSONObject().put("address", address))
        val nonce = challenge.optString("nonce")
        val message = challenge.optString("message")
        val expectedMessage = "BTC-WALLET-LOGIN-V1|$address|$nonce"
        require(nonce.matches(Regex("^[A-Za-z0-9_-]{40,60}$")) && message == expectedMessage) {
            "Account API returned an invalid or mismatched wallet login challenge"
        }
        val messageBytes = message.toByteArray(Charsets.UTF_8)
        val signature = try { signLoginMessage(messageBytes) } finally { messageBytes.fill(0) }
        require(signature.size == 64) { "V31 wallet login signature must be 64 bytes" }
        val signatureHex = signature.toHex()
        signature.fill(0)

        val result = post("/api/account/wallet-login",
            JSONObject()
                .put("address", address)
                .put("nonce", nonce)
                .put("public_key", publicKeyHex)
                .put("signature", signatureHex))
        require(result.optString("loginMethod") == "native-wallet") {
            "Account API did not confirm native-wallet authentication"
        }
        return result
    }

    fun currentUser(): JSONObject = get("/api/account/me")

    /** Creates a durable request only; server-side approval and fee setting are still required. */
    fun createBitcoinMainnetWithdrawalRequest(
        destination: String,
        amountSats: String,
        idempotencyKey: String = UUID.randomUUID().toString()
    ): JSONObject {
        require(MainnetDestinationValidator.validate(
            MainnetDestinationValidator.Network.BITCOIN_CORE, destination
        )) { "Destination is not a valid Bitcoin Core Mainnet address" }
        require(amountSats.matches(Regex("^[1-9][0-9]{0,14}$"))) {
            "Amount must be a positive integer number of satoshis"
        }
        require(idempotencyKey.matches(UUID_PATTERN)) { "Invalid withdrawal idempotency key" }
        val result = post("/api/account/bitcoin-mainnet/withdrawal/request",
            JSONObject()
                .put("destination", destination)
                .put("amountSats", amountSats)
                .put("idempotencyKey", idempotencyKey))
        require(result.optString("network") == "bitcoin-mainnet" &&
            result.optString("destination") == destination &&
            result.optString("amountSats") == amountSats &&
            result.optBoolean("approvalRequired") &&
            result.optBoolean("signingEnabled", true).not() &&
            result.optBoolean("broadcastEnabled", true).not() &&
            result.optString("status") in setOf("requested", "reviewing", "approved")) {
            "Bitcoin Mainnet withdrawal request response failed validation"
        }
        return result
    }

    /** Requests a server-priced quote for an already-created and approved withdrawal request. */
    fun quoteBitcoinMainnetWithdrawal(
        requestId: String,
        destination: String,
        amountSats: String
    ): JSONObject {
        validateWithdrawalInput(requestId, destination, amountSats)
        val result = post("/api/account/bitcoin-mainnet/withdrawal/quote",
            JSONObject()
                .put("requestId", requestId)
                .put("destination", destination)
                .put("amountSats", amountSats))
        require(result.optString("network") == "bitcoin-mainnet" &&
            result.optString("requestId") == requestId &&
            result.optString("destination") == destination &&
            result.optString("amountSats") == amountSats &&
            result.optBoolean("signingEnabled", true).not() &&
            result.optBoolean("broadcastEnabled", true).not()) {
            "Bitcoin Mainnet quote response failed network or fail-closed validation"
        }
        return result
    }

    /** Reserves the exact server-issued quote; this still does not sign or broadcast. */
    fun reserveBitcoinMainnetWithdrawal(quote: JSONObject): JSONObject {
        val requestId = quote.optString("requestId")
        val quoteId = quote.optString("quoteId")
        val destination = quote.optString("destination")
        val amountSats = quote.optString("amountSats")
        validateWithdrawalInput(requestId, destination, amountSats)
        require(quoteId.matches(UUID_PATTERN)) { "Invalid server quote identifier" }
        require(quote.optString("network") == "bitcoin-mainnet" &&
            quote.optBoolean("signingEnabled", true).not() &&
            quote.optBoolean("broadcastEnabled", true).not()) {
            "Only a fail-closed Bitcoin Mainnet quote can be reserved"
        }
        val allowed = listOf(
            "requestId", "quoteId", "destination", "amountSats", "feeSats",
            "totalInputSats", "feeRateSatVbyte", "estimatedVbytes",
            "quoteExpiresAt", "selectedOutpoints"
        )
        val body = JSONObject()
        for (key in allowed) if (quote.has(key)) body.put(key, quote.get(key))
        val result = post("/api/account/bitcoin-mainnet/withdrawal/reserve", body)
        require(result.optBoolean("reserved") &&
            result.optString("network") == "bitcoin-mainnet" &&
            result.optString("requestId") == requestId &&
            result.optString("quoteId") == quoteId &&
            result.optBoolean("signingEnabled", true).not() &&
            result.optBoolean("broadcastEnabled", true).not()) {
            "Bitcoin Mainnet reservation was not confirmed by the account API"
        }
        return result
    }

    private fun validateWithdrawalInput(requestId: String, destination: String, amountSats: String) {
        require(requestId.matches(UUID_PATTERN)) { "Invalid withdrawal request identifier" }
        require(MainnetDestinationValidator.validate(
            MainnetDestinationValidator.Network.BITCOIN_CORE, destination
        )) { "Destination is not a valid Bitcoin Core Mainnet address" }
        require(amountSats.matches(Regex("^[1-9][0-9]{0,15}$"))) {
            "Amount must be a positive integer number of satoshis"
        }
    }

    private fun get(path: String): JSONObject = request(path, null)

    private fun post(path: String, body: JSONObject): JSONObject = request(path, body)

    private fun request(path: String, body: JSONObject?): JSONObject {
        val url = URL(base + path)
        val connection = url.openConnection() as HttpURLConnection
        connection.instanceFollowRedirects = false
        connection.requestMethod = if (body == null) "GET" else "POST"
        connection.connectTimeout = 10_000
        connection.readTimeout = 15_000
        connection.setRequestProperty("Accept", "application/json")
        connection.setRequestProperty("Cache-Control", "no-store")
        connection.setRequestProperty("Origin", origin.toString())
        connection.setRequestProperty("Referer", base + "/")
        cookies.get(origin, emptyMap()).forEach { (name, values) ->
            if (values.isNotEmpty()) connection.setRequestProperty(name, values.joinToString("; "))
        }
        if (body != null) {
            connection.doOutput = true
            connection.setRequestProperty("Content-Type", "application/json")
            connection.outputStream.use { it.write(body.toString().toByteArray(Charsets.UTF_8)) }
        }
        return try {
            val code = connection.responseCode
            val setCookies = connection.headerFields.entries
                .firstOrNull { it.key.equals("Set-Cookie", ignoreCase = true) }
                ?.value?.filterNotNull().orEmpty()
            if (setCookies.isNotEmpty()) {
                cookies.put(origin, mapOf("Set-Cookie" to setCookies))
            }
            val stream = if (code in 200..299) connection.inputStream else connection.errorStream
            val text = stream?.bufferedReader(Charsets.UTF_8)?.use { it.readText().take(65_536) }.orEmpty()
            if (code !in 200..299) {
                throw IllegalStateException("Official account API returned HTTP $code: ${text.take(300)}")
            }
            val contentType = connection.contentType.orEmpty()
            require(contentType.lowercase(Locale.ROOT).startsWith("application/json")) {
                "Official account API returned a non-JSON response"
            }
            JSONObject(text)
        } finally {
            connection.disconnect()
        }
    }

    private fun sha256(value: ByteArray): ByteArray =
        MessageDigest.getInstance("SHA-256").digest(value)

    private fun hexToBytes(value: String): ByteArray =
        ByteArray(value.length / 2) { i -> value.substring(i * 2, i * 2 + 2).toInt(16).toByte() }

    private fun ByteArray.toHex(): String =
        joinToString("") { "%02x".format(Locale.ROOT, it) }

    internal companion object {
        val UUID_PATTERN = Regex("^[0-9a-f-]{36}$", RegexOption.IGNORE_CASE)
    }
}
