package org.bitcoinmainnet.wallet

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class WalletUtxoSelectorTest {
    private fun utxo(id: String, value: Long, coinbase: Boolean = false, height: Long = 0) =
        WalletUtxo(id.repeat(64), 0, value, coinbase, height)

    @Test fun excludesImmatureCoinbaseAndSelectsSmallestFirst() {
        val selected = WalletUtxoSelector.select(
            listOf(utxo("1", 900, coinbase = true, height = 95), utxo("2", 400), utxo("3", 700)),
            chainHeight = 100, coinbaseMaturity = 100, requiredSats = 650
        )
        assertEquals(listOf(400L, 700L), selected.inputs.map { it.valueSats })
        assertEquals(1100L, selected.totalSats)
        assertEquals(450L, selected.changeSats)
    }

    @Test fun acceptsCoinbaseAtExactMaturityBoundary() {
        val selected = WalletUtxoSelector.select(listOf(utxo("a", 1000, true, 1)), 100, 100, 900)
        assertEquals(100L, selected.changeSats)
    }

    @Test fun rejectsInsufficientFundsAndDuplicateOutpoints() {
        assertThrows(IllegalArgumentException::class.java) {
            WalletUtxoSelector.select(listOf(utxo("a", 100)), 100, 100, 101)
        }
        assertThrows(IllegalArgumentException::class.java) {
            WalletUtxoSelector.select(listOf(utxo("b", 100), utxo("b", 200)), 100, 100, 100)
        }
    }
}