package org.bitcoinmainnet.wallet

import org.json.JSONArray
import org.json.JSONObject
import java.math.BigDecimal
import java.math.RoundingMode
import java.net.HttpURLConnection
import java.net.URI
import java.net.URL
import java.security.MessageDigest
import java.util.Locale

/**
 * V31 native-BTC transaction construction and submission primitives.
 *
 * This class deliberately has no automatic retry: a timeout after POST may mean
 * the node accepted the transaction. The caller must refresh wallet state and
 * inspect history before offering another submission.
 */
internal class V31TransactionClient(
    private val baseUrl: String,
    private val signPreimage: (ByteArray) -> ByteArray
) {
    data class Review(
        val transaction: JSONObject,
        val txid: String,
        val recipient: String,
        val amountSatoshi: Long,
        val feeSatoshi: Long,
        val changeSatoshi: Long,
        val inputSatoshi: Long
    )

    data class Submission(
        val status: String,
        val txid: String,
        val peersAttempted: Int,
        val peersAccepted: Int
    )

    init {
        val uri = URI(baseUrl.trim().trimEnd('/'))
        require(uri.scheme.equals("https", true) && !uri.host.isNullOrBlank() &&
            uri.userInfo == null && (uri.rawPath.isNullOrEmpty() || uri.rawPath == "/") &&
            uri.query == null && uri.fragment == null) {
            "Mainnet transaction endpoint must be a clean HTTPS origin"
        }
    }

    fun build(
        balancePayload: JSONObject,
        senderAddress: String,
        publicKeyHex: String,
        recipient: String,
        amountText: String,
        feeSatoshi: Long = 0L
    ): Review {
        require(isV31Address(senderAddress)) { "عنوان محفظة المرسل غير صالح" }
        require(isV31Address(recipient)) { "عنوان Bitcoin Mainnet للمستلم غير صالح" }
        require(recipient != senderAddress) { "عنوان المستلم يطابق عنوان المرسل" }
        require(publicKeyHex.matches(Regex("^[0-9a-f]{64}$"))) { "مفتاح المحفظة العام غير صالح" }
        require(feeSatoshi >= 0L) { "رسوم المعاملة غير صالحة" }
        val amount = BigDecimal(amountText.trim())
            .movePointRight(8)
            .setScale(0, RoundingMode.UNNECESSARY)
            .longValueExact()
        require(amount > 0L) { "يجب أن يكون المبلغ أكبر من صفر" }
        require(amount <= Long.MAX_VALUE - feeSatoshi) { "المبلغ والرسوم يتجاوزان الحد" }
        val target = amount + feeSatoshi

        val spendable = balancePayload.optJSONArray("spendable_utxos")
            ?: throw IllegalStateException("العقدة لم تُرجع spendable_utxos؛ تم إيقاف الإرسال")
        val currentHeight = balancePayload.optLong("height", -1L)
        val maturity = balancePayload.optLong("coinbase_maturity", 100L)
        require(currentHeight >= 0L && maturity > 0L) { "بيانات ارتفاع السلسلة أو نضج التعدين غير صالحة" }
        val spendHeight = currentHeight + 1L
        val selected = JSONArray()
        val seen = HashSet<String>()
        var total = 0L
        for (i in 0 until spendable.length()) {
            val item = spendable.optJSONObject(i) ?: continue
            val outpoint = item.optJSONObject("outpoint") ?: continue
            val output = item.optJSONObject("output") ?: continue
            val txid = outpoint.optString("txid")
            val index = outpoint.optLong("index", -1L)
            val value = output.optLong("value", -1L)
            val owner = output.optString("address")
            val asset = output.optString("asset_id")
            val coinbase = item.optBoolean("coinbase", false)
            val createdHeight = item.optLong("height", -1L)
            val immatureCoinbase = coinbase &&
                (createdHeight < 0L || spendHeight < createdHeight || spendHeight - createdHeight < maturity)
            // Never spend immature mining rewards, tagged liquidity, AMM reserve, LP, or non-native assets.
            if (immatureCoinbase || owner != senderAddress || value <= 0L || index !in 0..0xffffffffL ||
                !txid.matches(Regex("^[0-9a-f]{64}$")) ||
                (asset.isNotEmpty() && asset != "btc:native") ||
                output.optString("liquidity_pool_id").isNotEmpty() ||
                output.optString("amm_reserve_pool_id").isNotEmpty() ||
                output.optString("lp_token_pool_id").isNotEmpty()) continue
            val key = "$txid:$index"
            if (!seen.add(key)) continue
            require(total <= Long.MAX_VALUE - value) { "قيمة المدخلات تتجاوز الحد" }
            total += value
            selected.put(JSONObject().put("txid", txid).put("index", index))
            if (total >= target) break
        }
        require(total >= target) { "الرصيد القابل للإنفاق غير كافٍ للمبلغ والرسوم" }
        val change = total - target

        val inputs = JSONArray()
        for (i in 0 until selected.length()) {
            val prev = selected.getJSONObject(i)
            inputs.put(JSONObject()
                .put("previous", JSONObject()
                    .put("txid", prev.getString("txid"))
                    .put("index", prev.getLong("index")))
                .put("public_key", "")
                .put("signature", ""))
        }
        val outputs = JSONArray()
            .put(JSONObject().put("value", amount).put("address", recipient))
        if (change > 0L) outputs.put(JSONObject().put("value", change).put("address", senderAddress))

        val tx = JSONObject()
            .put("inputs", inputs)
            .put("outputs", outputs)
            .put("id", "")
        for (i in 0 until inputs.length()) {
            inputs.getJSONObject(i).put("public_key", publicKeyHex)
        }
        // Build an unsigned review only. No private-key operation occurs before explicit confirmation.
        return Review(tx, "", recipient, amount, feeSatoshi, change, total)
    }

    /** Signs only after the user confirms the exact reviewed transaction. */
    fun sign(review: Review): Review {
        require(review.txid.isEmpty() && review.transaction.optString("id").isEmpty()) {
            "المعاملة سبق توقيعها أو لم تعد في حالة المراجعة"
        }
        val tx = JSONObject(review.transaction.toString())
        val inputs = tx.getJSONArray("inputs")
        for (i in 0 until inputs.length()) {
            val input = inputs.getJSONObject(i)
            require(input.optString("signature").isEmpty()) { "المعاملة تحتوي توقيعاً مسبقاً" }
            val preimage = signingBytes(tx, i)
            val signature = try { signPreimage(preimage) } finally { preimage.fill(0) }
            require(signature.size == 64) { "توقيع Ed25519 غير صالح" }
            input.put("signature", signature.toHex())
            signature.fill(0)
        }
        val outputs = tx.getJSONArray("outputs")
        val txid = doubleSha256(canonicalTransactionJson(inputs, outputs, ""))
        tx.put("id", txid)
        return review.copy(transaction = tx, txid = txid)
    }

    fun submit(review: Review): Submission {
        require(review.txid.matches(Regex("^[0-9a-f]{64}$")) &&
            review.transaction.optString("id") == review.txid) {
            "يجب توقيع المعاملة بعد التأكيد قبل إرسالها"
        }
        val connection = URL(baseUrl.trimEnd('/') + "/tx").openConnection() as HttpURLConnection
        connection.instanceFollowRedirects = false
        connection.requestMethod = "POST"
        connection.connectTimeout = 10_000
        connection.readTimeout = 20_000
        connection.doOutput = true
        connection.setRequestProperty("Content-Type", "application/json")
        connection.setRequestProperty("Accept", "application/json")
        connection.setRequestProperty("Cache-Control", "no-store")
        return try {
            val body = review.transaction.toString().toByteArray(Charsets.UTF_8)
            require(body.size <= 1 shl 20) { "المعاملة تتجاوز حد العقدة" }
            connection.outputStream.use { it.write(body) }
            val code = connection.responseCode
            val stream = if (code in 200..299) connection.inputStream else connection.errorStream
            val responseText = stream?.bufferedReader(Charsets.UTF_8)?.use { it.readText().take(65_536) }.orEmpty()
            if (code != 202) {
                val message = try { JSONObject(responseText).optString("error", responseText) } catch (_: Exception) { responseText }
                throw IllegalStateException("رفضت العقدة المعاملة (HTTP $code): ${message.take(240)}")
            }
            val response = JSONObject(responseText)
            val returnedId = response.optString("txid")
            require(returnedId == review.txid) { "استجابة العقدة لا تطابق معرّف المعاملة الموقّعة" }
            Submission(
                response.optString("status"),
                returnedId,
                response.optInt("peers_attempted"),
                response.optInt("peers_accepted")
            )
        } finally {
            connection.disconnect()
        }
    }

    private fun signingBytes(tx: JSONObject, inputIndex: Int): ByteArray {
        val inputs = tx.getJSONArray("inputs")
        val outputs = tx.getJSONArray("outputs")
        val inputJson = buildString {
            append("[")
            for (i in 0 until inputs.length()) {
                if (i > 0) append(",")
                val item = inputs.getJSONObject(i)
                val previous = item.getJSONObject("previous")
                val publicKey = if (i == inputIndex) item.getString("public_key") else ""
                append("{\"previous\":{\"txid\":\"")
                append(previous.getString("txid"))
                append("\",\"index\":")
                append(previous.getLong("index"))
                append("},\"public_key\":\"")
                append(publicKey)
                append("\",\"signature\":\"\"}")
            }
            append("]")
        }
        return ("{\"tx\":{\"inputs\":" + inputJson +
            ",\"outputs\":" + canonicalOutputs(outputs) + ",\"id\":\"\"},\"input\":" +
            inputIndex + "}").toByteArray(Charsets.UTF_8)
    }

    private fun canonicalTransactionJson(inputs: JSONArray, outputs: JSONArray, id: String): ByteArray =
        ("{\"inputs\":" + canonicalInputs(inputs) +
            ",\"outputs\":" + canonicalOutputs(outputs) +
            ",\"id\":\"" + id + "\"}").toByteArray(Charsets.UTF_8)

    private fun canonicalInputs(inputs: JSONArray): String = buildString {
        append("[")
        for (i in 0 until inputs.length()) {
            if (i > 0) append(",")
            val item = inputs.getJSONObject(i)
            val previous = item.getJSONObject("previous")
            append("{\"previous\":{\"txid\":\"")
            append(previous.getString("txid"))
            append("\",\"index\":")
            append(previous.getLong("index"))
            append("},\"public_key\":\"")
            append(item.getString("public_key"))
            append("\",\"signature\":\"")
            append(item.getString("signature"))
            append("\"}")
        }
        append("]")
    }

    private fun canonicalOutputs(outputs: JSONArray): String = buildString {
        append("[")
        for (i in 0 until outputs.length()) {
            if (i > 0) append(",")
            val item = outputs.getJSONObject(i)
            append("{\"value\":")
            append(item.getLong("value"))
            append(",\"address\":\"")
            append(item.getString("address"))
            append("\"}")
        }
        append("]")
    }

    private fun isV31Address(value: String) = value.matches(Regex("^btc[0-9a-f]{64}$"))

    private fun doubleSha256(bytes: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256")
        val first = digest.digest(bytes)
        return digest.digest(first).toHex()
    }

    private fun ByteArray.toHex(): String = joinToString("") { "%02x".format(Locale.ROOT, it) }
}
