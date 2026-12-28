package org.bitcoinmainnet.wallet

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class BitcoinCoreUtxoSelectorTest {
    private fun utxo(
        id: Char,
        sats: Long,
        safe: Boolean = true,
        spendable: Boolean = true,
        solvable: Boolean = true,
        confirmations: Long = 6,
        coinbase: Boolean = false
    ) = BitcoinCoreMainnetRpc.UnspentOutput(
        id.toString().repeat(64), 0, sats,
        "1BoatSLRHtKNngkdXEeobR76b53LETtpyT", "76a914" + "11".repeat(20) + "88ac",
        confirmations, spendable, solvable, safe, coinbase
    )

    private fun request(
        target: Long = 50_000,
        maxFee: Long = 10_000,
        changeScriptBytes: Int? = 25
    ) = BitcoinCoreUtxoSelector.Request(
        targetSatoshis = target,
        feeRateSatPerVbyte = 10.0,
        destinationScriptBytes = 25,
        changeScriptBytes = changeScriptBytes,
        inputVbytes = 148,
        dustThresholdSatoshis = 546,
        maxFeeSatoshis = maxFee
    )

    @Test
    fun selectsEligibleInputsAndCreatesNonDustChange() {
        val plan = BitcoinCoreUtxoSelector.plan(
            listOf(utxo('a', 80_000), utxo('b', 20_000)),
            request()
        )
        assertEquals(80_000L, plan.totalInputSatoshis)
        assertEquals(50_000L, plan.targetSatoshis)
        assertTrue(plan.changeIncluded)
        assertTrue(plan.changeSatoshis >= 546L)
        assertEquals(plan.totalInputSatoshis - plan.targetSatoshis - plan.feeSatoshis,
            plan.changeSatoshis)
        assertEquals(1, plan.selected.size)
    }

    @Test
    fun excludesUnsafeUnspendableUnsolvableAndImmatureCoinbaseOutputs() {
        val plan = BitcoinCoreUtxoSelector.plan(
            listOf(
                utxo('a', 100_000, safe = false),
                utxo('b', 100_000, spendable = false),
                utxo('c', 100_000, solvable = false),
                utxo('d', 100_000, confirmations = 99, coinbase = true),
                utxo('e', 80_000)
            ),
            request()
        )
        assertEquals(listOf("e".repeat(64)), plan.selected.map { it.txid })
    }

    @Test
    fun absorbsDustRemainderIntoFeeWithoutCreatingChange() {
        val plan = BitcoinCoreUtxoSelector.plan(
            listOf(utxo('a', 51_000)),
            request(target = 50_000, changeScriptBytes = 25)
        )
        assertFalse(plan.changeIncluded)
        assertEquals(0L, plan.changeSatoshis)
        assertEquals(1_000L, plan.feeSatoshis)
    }

    @Test
    fun rejectsInsufficientFundsAfterFees() {
        var rejected = false
        try {
            BitcoinCoreUtxoSelector.plan(listOf(utxo('a', 50_100)), request())
        } catch (_: IllegalArgumentException) {
            rejected = true
        }
        assertTrue(rejected)
    }

    @Test
    fun rejectsFeeAboveUserMaximum() {
        var rejected = false
        try {
            BitcoinCoreUtxoSelector.plan(
                listOf(utxo('a', 60_000)),
                request(target = 50_000, maxFee = 100, changeScriptBytes = null)
            )
        } catch (_: IllegalArgumentException) {
            rejected = true
        }
        assertTrue(rejected)
    }

    @Test
    fun rejectsDuplicateOutpointsAndInvalidFeeInputs() {
        val duplicate = utxo('a', 80_000)
        var duplicateRejected = false
        try {
            BitcoinCoreUtxoSelector.plan(listOf(duplicate, duplicate), request())
        } catch (_: IllegalArgumentException) {
            duplicateRejected = true
        }
        assertTrue(duplicateRejected)

        var rateRejected = false
        try {
            BitcoinCoreUtxoSelector.plan(
                listOf(utxo('b', 80_000)),
                request().copy(feeRateSatPerVbyte = Double.NaN)
            )
        } catch (_: IllegalArgumentException) {
            rateRejected = true
        }
        assertTrue(rateRejected)
    }
}
