package org.bitcoinmainnet.wallet

import kotlin.math.ceil

/**
 * Deterministic, read-only coin-selection planner.
 *
 * It does not construct transaction bytes or sign. Input vbytes and output
 * scripts must come from the selected, locally verified script templates.
 */
internal object BitcoinCoreUtxoSelector {
    data class Request(
        val targetSatoshis: Long,
        val feeRateSatPerVbyte: Double,
        val destinationScriptBytes: Int,
        val changeScriptBytes: Int?,
        val inputVbytes: Int,
        val dustThresholdSatoshis: Long,
        val maxFeeSatoshis: Long
    )

    data class Plan(
        val selected: List<BitcoinCoreMainnetRpc.UnspentOutput>,
        val totalInputSatoshis: Long,
        val targetSatoshis: Long,
        val feeSatoshis: Long,
        val changeSatoshis: Long,
        val estimatedVbytes: Long,
        val changeIncluded: Boolean
    )

    fun plan(
        candidates: List<BitcoinCoreMainnetRpc.UnspentOutput>,
        request: Request
    ): Plan {
        require(request.targetSatoshis > 0) { "Send amount must be positive" }
        require(request.feeRateSatPerVbyte.isFinite() && request.feeRateSatPerVbyte > 0.0) {
            "A positive Bitcoin Core fee estimate is required"
        }
        require(request.destinationScriptBytes in 1..10_000) { "Destination script size is invalid" }
        require(request.changeScriptBytes == null || request.changeScriptBytes in 1..10_000) {
            "Change script size is invalid"
        }
        require(request.inputVbytes in 1..100_000) { "Input size estimate is invalid" }
        require(request.dustThresholdSatoshis >= 0 && request.maxFeeSatoshis > 0) {
            "Dust threshold or maximum fee is invalid"
        }
        require(candidates.map { it.txid to it.vout }.distinct().size == candidates.size) {
            "Duplicate UTXO outpoints are not allowed"
        }

        val eligible = candidates.filter { it.eligibleForSelection() }
            .sortedWith(compareByDescending<BitcoinCoreMainnetRpc.UnspentOutput> { it.satoshis }
                .thenBy { it.txid }.thenBy { it.vout })
        require(eligible.isNotEmpty()) { "No confirmed, safe, spendable Bitcoin UTXOs are available" }

        val selected = ArrayList<BitcoinCoreMainnetRpc.UnspentOutput>()
        var total = 0L
        for (utxo in eligible) {
            selected.add(utxo)
            total = Math.addExact(total, utxo.satoshis)

            val noChangeVbytes = estimateVbytes(
                selected.size, request.inputVbytes,
                listOf(request.destinationScriptBytes)
            )
            val noChangeFee = fee(noChangeVbytes, request.feeRateSatPerVbyte)
            if (total >= Math.addExact(request.targetSatoshis, noChangeFee)) {
                val remainder = total - request.targetSatoshis - noChangeFee
                val changeBytes = request.changeScriptBytes
                if (changeBytes != null) {
                    val withChangeVbytes = estimateVbytes(
                        selected.size, request.inputVbytes,
                        listOf(request.destinationScriptBytes, changeBytes)
                    )
                    val withChangeFee = fee(withChangeVbytes, request.feeRateSatPerVbyte)
                    if (total >= Math.addExact(Math.addExact(request.targetSatoshis, withChangeFee),
                            request.dustThresholdSatoshis)) {
                        val change = total - request.targetSatoshis - withChangeFee
                        require(withChangeFee <= request.maxFeeSatoshis) {
                            "Estimated Bitcoin fee exceeds the user's maximum"
                        }
                        return Plan(selected.toList(), total, request.targetSatoshis,
                            withChangeFee, change, withChangeVbytes, true)
                    }
                }

                // If change would be dust or no change script is available,
                // absorb the remainder as fee rather than create a dust output.
                val actualFee = total - request.targetSatoshis
                require(actualFee <= request.maxFeeSatoshis) {
                    "Fee required without a change output exceeds the user's maximum"
                }
                return Plan(selected.toList(), total, request.targetSatoshis,
                    actualFee, 0L, noChangeVbytes, false)
            }
        }
        throw IllegalArgumentException("Insufficient eligible Bitcoin Mainnet funds including estimated network fee")
    }

    private fun estimateVbytes(inputCount: Int, inputVbytes: Int, outputScriptBytes: List<Int>): Long {
        // 4-byte version + compact-size input count + inputs + compact-size output count
        // + serialized outputs + 4-byte locktime. CompactSize is bounded by this planner.
        var size = 8L + compactSizeBytes(inputCount) + compactSizeBytes(outputScriptBytes.size)
        size = Math.addExact(size, Math.multiplyExact(inputCount.toLong(), inputVbytes.toLong()))
        for (scriptBytes in outputScriptBytes) {
            size = Math.addExact(size, 8L + compactSizeBytes(scriptBytes) + scriptBytes)
        }
        return size
    }

    private fun compactSizeBytes(value: Int): Long = when {
        value < 253 -> 1L
        value <= 0xffff -> 3L
        else -> 5L
    }

    private fun fee(vbytes: Long, rate: Double): Long {
        val amount = ceil(vbytes.toDouble() * rate)
        require(amount.isFinite() && amount > 0.0 && amount <= Long.MAX_VALUE.toDouble()) {
            "Estimated Bitcoin fee is outside the supported range"
        }
        return amount.toLong()
    }
}
