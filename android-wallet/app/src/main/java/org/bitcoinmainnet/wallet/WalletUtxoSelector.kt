package org.bitcoinmainnet.wallet

internal data class WalletUtxo(
    val txid: String,
    val index: Long,
    val valueSats: Long,
    val coinbase: Boolean,
    val height: Long,
    val address: String,
    val assetId: String
)

internal data class UtxoSelection(
    val inputs: List<WalletUtxo>,
    val totalSats: Long,
    val changeSats: Long
)

/** Deterministic preview selector. It never signs or constructs a consensus transaction. */
internal object WalletUtxoSelector {
    fun select(
        utxos: List<WalletUtxo>,
        chainHeight: Long,
        coinbaseMaturity: Int,
        requiredSats: Long,
        expectedAddress: String
    ): UtxoSelection {
        require(chainHeight >= 0) { "Invalid chain height." }
        require(coinbaseMaturity >= 0) { "Invalid coinbase maturity." }
        require(requiredSats > 0) { "Required amount must be positive." }
        require(expectedAddress.matches(Regex("^btc[0-9a-f]{64}$"))) { "Invalid expected wallet address." }
        require(chainHeight < Long.MAX_VALUE) { "Chain height overflow." }
        val nextHeight = chainHeight + 1
        val seen = HashSet<String>()
        val eligible = utxos.filter { u ->
            require(u.txid.matches(Regex("^[0-9a-f]{64}$")) && u.index >= 0) { "Invalid UTXO outpoint." }
            require(u.valueSats > 0 && u.height >= 0) { "Invalid UTXO value or height." }
            require(u.address == expectedAddress) { "UTXO does not belong to the connected wallet address." }
            require(u.assetId.isEmpty() || u.assetId == "btc:native") { "Non-native assets cannot fund a BTC transfer." }
            require(seen.add(u.txid + ":" + u.index)) { "Duplicate UTXO outpoint." }
            !u.coinbase || (nextHeight >= u.height && nextHeight - u.height >= coinbaseMaturity.toLong())
        }.sortedWith(compareBy<WalletUtxo> { it.valueSats }.thenBy { it.txid }.thenBy { it.index })
        val selected = mutableListOf<WalletUtxo>()
        var total = 0L
        for (utxo in eligible) {
            require(total <= Long.MAX_VALUE - utxo.valueSats) { "UTXO total overflow." }
            total += utxo.valueSats
            selected += utxo
            if (total >= requiredSats) break
        }
        require(total >= requiredSats) { "Available mature, unreserved UTXOs do not cover amount plus fee." }
        return UtxoSelection(selected, total, total - requiredSats)
    }
}