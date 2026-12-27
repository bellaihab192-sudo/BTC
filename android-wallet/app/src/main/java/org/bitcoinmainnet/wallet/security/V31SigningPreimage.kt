package org.bitcoinmainnet.wallet.security

/**
 * Produces the exact V31 Go JSON signing preimage for an already-reviewed transaction.
 * This codec is serialization-only: it never creates keys, signs, or broadcasts.
 */
object V31SigningPreimage {
    data class Outpoint(val txid: String, val index: Long)
    data class Input(val previous: Outpoint, val publicKey: String = "", val signature: String = "")
    data class Output(
        val value: Long,
        val address: String,
        val assetId: String = "",
        val liquidityPoolId: String = "",
        val ammReservePoolId: String = "",
        val lpTokenPoolId: String = ""
    )
    data class Transaction(
        val inputs: List<Input>,
        val outputs: List<Output>,
        val liquidityAction: String = "",
        val ammAction: String = "",
        val ammPoolId: String = "",
        val ammAsset0: String = "",
        val ammAsset1: String = "",
        val ammFeeBps: Long = 0,
        val ammFeeAsset: String = "",
        val poolId: String = "",
        val coinbaseHeight: Long = 0,
        val id: String = ""
    )

    fun forInput(tx: Transaction, inputIndex: Int): ByteArray {
        require(inputIndex in tx.inputs.indices) { "V31 signing input index out of range." }
        tx.inputs.forEach { input ->
            require(input.previous.txid.matches(Regex("^[0-9a-f]{64}$"))) { "V31 outpoint txid must be 32-byte lowercase hex." }
            require(input.previous.index in 0L..0xffff_ffffL) { "V31 outpoint index exceeds uint32." }
        }
        tx.outputs.forEach { output ->
            require(output.value > 0) { "V31 output value must be positive." }
            require(output.address.matches(Regex("^btc[0-9a-f]{64}$"))) { "V31 output address is not canonical." }
        }
        val normalized = tx.copy(
            inputs = tx.inputs.mapIndexed { index, input ->
                input.copy(
                    publicKey = if (index == inputIndex) input.publicKey else "",
                    signature = ""
                )
            },
            id = ""
        )
        val json = buildString {
            append("{\"tx\":")
            appendTransaction(this, normalized)
            append(",\"input\":")
            append(inputIndex)
            append("}")
        }
        return json.toByteArray(Charsets.UTF_8)
    }

    /** Computes the V31 transaction ID: double-SHA256 of Go-compatible transaction JSON with id blank. */
    fun transactionId(tx: Transaction): String {
        val json = buildString { appendTransaction(this, tx.copy(id = "")) }
            .toByteArray(Charsets.UTF_8)
        val first = java.security.MessageDigest.getInstance("SHA-256").digest(json)
        val second = java.security.MessageDigest.getInstance("SHA-256").digest(first)
        return second.joinToString("") { "%02x".format(it) }
    }

    private fun appendTransaction(out: StringBuilder, tx: Transaction) {
        out.append("{\"inputs\":[")
        tx.inputs.forEachIndexed { i, input ->
            if (i > 0) out.append(',')
            out.append("{\"previous\":{\"txid\":")
            quote(out, input.previous.txid)
            out.append(",\"index\":").append(input.previous.index)
            out.append("},\"public_key\":")
            quote(out, input.publicKey)
            out.append(",\"signature\":")
            quote(out, input.signature)
            out.append('}')
        }
        out.append("],\"outputs\":[")
        tx.outputs.forEachIndexed { i, output ->
            if (i > 0) out.append(',')
            out.append("{\"value\":").append(output.value).append(",\"address\":")
            quote(out, output.address)
            if (output.assetId.isNotEmpty()) { out.append(",\"asset_id\":"); quote(out, output.assetId) }
            if (output.liquidityPoolId.isNotEmpty()) { out.append(",\"liquidity_pool_id\":"); quote(out, output.liquidityPoolId) }
            if (output.ammReservePoolId.isNotEmpty()) { out.append(",\"amm_reserve_pool_id\":"); quote(out, output.ammReservePoolId) }
            if (output.lpTokenPoolId.isNotEmpty()) { out.append(",\"lp_token_pool_id\":"); quote(out, output.lpTokenPoolId) }
            out.append('}')
        }
        out.append(']')
        if (tx.liquidityAction.isNotEmpty()) { out.append(",\"liquidity_action\":"); quote(out, tx.liquidityAction) }
        if (tx.ammAction.isNotEmpty()) { out.append(",\"amm_action\":"); quote(out, tx.ammAction) }
        if (tx.ammPoolId.isNotEmpty()) { out.append(",\"amm_pool_id\":"); quote(out, tx.ammPoolId) }
        if (tx.ammAsset0.isNotEmpty()) { out.append(",\"amm_asset0\":"); quote(out, tx.ammAsset0) }
        if (tx.ammAsset1.isNotEmpty()) { out.append(",\"amm_asset1\":"); quote(out, tx.ammAsset1) }
        if (tx.ammFeeBps != 0L) out.append(",\"amm_fee_bps\":").append(tx.ammFeeBps)
        if (tx.ammFeeAsset.isNotEmpty()) { out.append(",\"amm_fee_asset\":"); quote(out, tx.ammFeeAsset) }
        if (tx.poolId.isNotEmpty()) { out.append(",\"liquidity_pool_id\":"); quote(out, tx.poolId) }
        if (tx.coinbaseHeight != 0L) out.append(",\"coinbase_height\":").append(tx.coinbaseHeight)
        out.append(",\"id\":")
        quote(out, tx.id)
        out.append('}')
    }

    /** Mirrors Go encoding/json string quoting, including HTML and U+2028/U+2029 escaping. */
    private fun quote(out: StringBuilder, value: String) {
        out.append('"')
        value.forEach { ch ->
            when (ch) {
                '"' -> out.append("\\\"")
                '\\' -> out.append("\\\\")
                '\b' -> out.append("\\b")
                '\u000c' -> out.append("\\f")
                '\n' -> out.append("\\n")
                '\r' -> out.append("\\r")
                '\t' -> out.append("\\t")
                '<' -> out.append("\\u003c")
                '>' -> out.append("\\u003e")
                '&' -> out.append("\\u0026")
                '\u2028' -> out.append("\\u2028")
                '\u2029' -> out.append("\\u2029")
                else -> if (ch.code < 0x20) out.append("\\u%04x".format(ch.code)) else out.append(ch)
            }
        }
        out.append('"')
    }
}
