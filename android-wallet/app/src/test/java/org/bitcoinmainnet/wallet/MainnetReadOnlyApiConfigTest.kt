package org.bitcoinmainnet.wallet

import org.junit.Assert.assertNotNull
import org.junit.Assert.fail
import org.junit.Test

class MainnetReadOnlyApiConfigTest {
    @Test fun acceptsHttpsNodeUrl() {
        assertNotNull(MainnetReadOnlyApi("https://node.example"))
    }

    @Test fun rejectsPlainHttpNodeUrl() {
        try {
            MainnetReadOnlyApi("http://node.example")
            fail("Plain HTTP must never be accepted for Mainnet wallet reads")
        } catch (_: IllegalArgumentException) {
            // Expected: wallet identity and balance must be protected in transit.
        }
    }

    @Test fun rejectsCredentialsEmbeddedInNodeUrl() {
        try {
            MainnetReadOnlyApi("https://wallet:secret@node.example")
            fail("Credentials embedded in a node URL must be rejected")
        } catch (_: IllegalArgumentException) {
            // Expected: secrets must not be placed in URL strings.
        }
    }

    @Test fun rejectsQueryAndFragmentInNodeBaseUrl() {
        for (url in listOf("https://node.example?token=secret", "https://node.example/#wallet")) {
            try {
                MainnetReadOnlyApi(url)
                fail("Query and fragment components must not be accepted in the API base URL")
            } catch (_: IllegalArgumentException) {
                // Expected: API paths must be appended to a clean origin.
            }
        }
    }

    @Test fun acceptsOnlyActiveV31BitcoinMainnetIdentity() {
        val api = MainnetReadOnlyApi("https://node.example")
        val valid = org.json.JSONObject().apply {
            put("chain_id", "btc-mainnet-v10")
            put("symbol", "BTC")
            put("decimals", 8)
            put("proof_of_work", "double_sha256")
            put("network_status", "mainnet_active")
            put("genesis_hash", MainnetReadOnlyApi.EXPECTED_V31_GENESIS_HASH)
            put("active_peer_count", 1)
            put("synchronized_peer_count", 1)
        }
        api.validateIdentity(valid)
    }

    @Test fun rejectsMainnetIdentityWithoutSynchronizedPeerEvidence() {
        val api = MainnetReadOnlyApi("https://node.example")
        val invalid = org.json.JSONObject().apply {
            put("chain_id", "btc-mainnet-v10")
            put("symbol", "BTC")
            put("decimals", 8)
            put("proof_of_work", "double_sha256")
            put("network_status", "mainnet_active")
            put("genesis_hash", "a".repeat(64))
            put("active_peer_count", 1)
            put("synchronized_peer_count", 0)
        }
        try {
            api.validateIdentity(invalid)
            fail("A node without a synchronized peer must not be accepted as active")
        } catch (_: IllegalArgumentException) {
            // Expected: readiness requires at least one synchronized peer.
        }
    }

    @Test fun rejectsWrongGenesisHash() {
        val api = MainnetReadOnlyApi("https://node.example")
        val invalid = org.json.JSONObject().apply {
            put("chain_id", "btc-mainnet-v10")
            put("symbol", "BTC")
            put("decimals", 8)
            put("proof_of_work", "double_sha256")
            put("network_status", "mainnet_active")
            put("genesis_hash", "a".repeat(64))
            put("active_peer_count", 1)
            put("synchronized_peer_count", 1)
        }
        try {
            api.validateIdentity(invalid)
            fail("A different 32-byte genesis hash must be rejected")
        } catch (_: IllegalArgumentException) {
            // Expected: genesis hash must be 32-byte hexadecimal.
        }
    }

    @Test fun rejectsBaseUrlWithPath() {
        try {
            MainnetReadOnlyApi("https://node.example/api")
            fail("The node URL must be an origin; API paths are added by the client")
        } catch (_: IllegalArgumentException) {
            // Expected: avoid silently duplicating or redirecting API paths.
        }
    }

    @Test fun rejectsMalformedHttpsAuthority() {
        try {
            MainnetReadOnlyApi("https://")
            fail("An HTTPS scheme without a host is not a valid node URL")
        } catch (_: IllegalArgumentException) {
            // Expected: a real host is required.
        }
    }

    @Test fun acceptsCompleteWalletReadPayloadsForExactAddress() {
        val api = MainnetReadOnlyApi("https://node.example")
        val address = "btc" + "1".repeat(64)
        val balance = org.json.JSONObject().apply {
            put("network_id", "btc-mainnet-v10")
            put("address", address)
            put("confirmed_balance_satoshi", 100L)
            put("projected_balance_satoshi", 125L)
            put("spendable_balance_satoshi", 100L)
            put("pending_spent_satoshi", 0L)
            put("pending_received_satoshi", 25L)
            put("height", 12)
            put("coinbase_maturity", 100)
            put("utxos", org.json.JSONArray())
            put("spendable_utxos", org.json.JSONArray())
        }
        val history = org.json.JSONObject().apply {
            put("network_id", "btc-mainnet-v10")
            put("address", address)
            put("transactions", org.json.JSONArray())
        }
        api.validateWalletPayloads(balance, history, address)
    }

    @Test fun rejectsMissingBalanceFieldsInsteadOfDisplayingZero() {
        val api = MainnetReadOnlyApi("https://node.example")
        val address = "btc" + "1".repeat(64)
        val balance = org.json.JSONObject().apply {
            put("network_id", "btc-mainnet-v10")
            put("address", address)
            put("utxos", org.json.JSONArray())
        }
        val history = org.json.JSONObject().apply {
            put("network_id", "btc-mainnet-v10")
            put("address", address)
            put("transactions", org.json.JSONArray())
        }
        try {
            api.validateWalletPayloads(balance, history, address)
            fail("An incomplete response must not be interpreted as a zero balance")
        } catch (_: IllegalArgumentException) {
            // Expected: every displayed balance field must be present and numeric.
        }
    }

    @Test fun rejectsWalletPayloadForDifferentAddress() {
        val api = MainnetReadOnlyApi("https://node.example")
        val address = "btc" + "1".repeat(64)
        val balance = org.json.JSONObject().apply {
            put("network_id", "btc-mainnet-v10")
            put("address", "btc" + "2".repeat(64))
            put("confirmed_balance_satoshi", 0L)
            put("projected_balance_satoshi", 0L)
            put("spendable_balance_satoshi", 0L)
            put("pending_spent_satoshi", 0L)
            put("pending_received_satoshi", 0L)
            put("height", 1)
            put("utxos", org.json.JSONArray())
        }
        val history = org.json.JSONObject().apply {
            put("network_id", "btc-mainnet-v10")
            put("address", address)
            put("transactions", org.json.JSONArray())
        }
        try {
            api.validateWalletPayloads(balance, history, address)
            fail("A response for another address must be rejected")
        } catch (_: IllegalArgumentException) {
            // Expected: data from another wallet must never be displayed.
        }
    }

}
