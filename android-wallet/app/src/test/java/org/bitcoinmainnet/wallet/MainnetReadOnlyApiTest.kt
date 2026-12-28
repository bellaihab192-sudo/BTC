package org.bitcoinmainnet.wallet

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertTrue
import org.junit.Test

class MainnetReadOnlyApiTest {
    private val address = "btc" + "1".repeat(64)

    private fun balance(): JSONObject = JSONObject()
        .put("network_id", "btc-mainnet-v10")
        .put("address", address)
        .put("confirmed_balance_satoshi", 1_000L)
        .put("projected_balance_satoshi", 1_000L)
        .put("spendable_balance_satoshi", 1_000L)
        .put("pending_spent_satoshi", 0L)
        .put("pending_received_satoshi", 0L)
        .put("height", 200L)
        .put("coinbase_maturity", 100L)
        .put("utxos", JSONArray())
        .put("spendable_utxos", JSONArray())

    private fun history(): JSONObject = JSONObject()
        .put("network_id", "btc-mainnet-v10")
        .put("address", address)
        .put("transactions", JSONArray())

    @Test
    fun acceptsNodeBalanceWithDistinctFullAndSpendableUtxoSets() {
        MainnetReadOnlyApi("https://node.example")
            .validateWalletPayloads(balance(), history(), address)
    }

    @Test
    fun rejectsBalanceWithoutNodeFilteredSpendableUtxos() {
        val payload = balance().apply { remove("spendable_utxos") }
        var rejected = false
        try {
            MainnetReadOnlyApi("https://node.example")
                .validateWalletPayloads(payload, history(), address)
        } catch (_: IllegalArgumentException) {
            rejected = true
        }
        assertTrue(rejected)
    }

    @Test
    fun rejectsBalanceWithoutCoinbaseMaturityPolicy() {
        val payload = balance().apply { remove("coinbase_maturity") }
        var rejected = false
        try {
            MainnetReadOnlyApi("https://node.example")
                .validateWalletPayloads(payload, history(), address)
        } catch (_: IllegalArgumentException) {
            rejected = true
        }
        assertTrue(rejected)
    }
}
