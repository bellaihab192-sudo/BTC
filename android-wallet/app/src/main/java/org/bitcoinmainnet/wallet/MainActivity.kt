package org.bitcoinmainnet.wallet

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.math.BigDecimal
import java.math.RoundingMode
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent { WalletScreen() }
    }
}

private data class WalletSnapshot(
    val networkStatus: String,
    val height: Long,
    val confirmed: String,
    val spendable: String,
    val pendingReceived: String,
    val pendingSpent: String,
    val history: List<String>
)

@androidx.compose.runtime.Composable
private fun WalletScreen() {
    var nodeUrl by remember { mutableStateOf("") }
    var address by remember { mutableStateOf("") }
    var snapshot by remember { mutableStateOf<WalletSnapshot?>(null) }
    var message by remember { mutableStateOf("Connect to your Bitcoin Mainnet V31 node.") }
    var loading by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()

    MaterialTheme {
        Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
            Column(
                modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                Text("Bitcoin Mainnet", style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
                Text("Official BTC wallet · V31 · Read-only build", style = MaterialTheme.typography.bodyMedium)
                Card(Modifier.fillMaxWidth()) {
                    Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("Node connection", fontWeight = FontWeight.SemiBold)
                        OutlinedTextField(
                            value = nodeUrl,
                            onValueChange = { nodeUrl = it },
                            modifier = Modifier.fillMaxWidth(),
                            label = { Text("HTTPS node URL") },
                            placeholder = { Text("https://your-mainnet-node.example") },
                            singleLine = true
                        )
                        OutlinedTextField(
                            value = address,
                            onValueChange = { address = it.trim() },
                            modifier = Modifier.fillMaxWidth(),
                            label = { Text("BTC Mainnet address") },
                            placeholder = { Text("btc + 64 hexadecimal characters") },
                            singleLine = true
                        )
                        Button(
                            enabled = !loading,
                            onClick = {
                                scope.launch {
                                    loading = true
                                    message = "Reading Mainnet node…"
                                    try {
                                        snapshot = loadWallet(nodeUrl, address)
                                        message = "Node data loaded. Balances are read-only."
                                    } catch (e: Exception) {
                                        snapshot = null
                                        message = e.message ?: "Unable to read node data."
                                    } finally {
                                        loading = false
                                    }
                                }
                            },
                            modifier = Modifier.fillMaxWidth()
                        ) { Text(if (loading) "Connecting…" else "Refresh wallet") }
                        Text(message, style = MaterialTheme.typography.bodySmall)
                    }
                }
                snapshot?.let { data ->
                    Card(Modifier.fillMaxWidth()) {
                        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text("Network status", fontWeight = FontWeight.SemiBold)
                            Text("btc-mainnet-v10 · " + data.networkStatus)
                            Text("Block height: " + data.height)
                            Spacer(Modifier.height(4.dp))
                            Text("Confirmed balance", style = MaterialTheme.typography.labelLarge)
                            Text(data.confirmed + " BTC", style = MaterialTheme.typography.headlineSmall)
                            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                Text("Spendable")
                                Text(data.spendable + " BTC", fontWeight = FontWeight.SemiBold)
                            }
                            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                Text("Pending received")
                                Text(data.pendingReceived + " BTC")
                            }
                            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                Text("Pending spent")
                                Text(data.pendingSpent + " BTC")
                            }
                        }
                    }
                    Card(Modifier.fillMaxWidth()) {
                        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text("Recent activity", fontWeight = FontWeight.SemiBold)
                            if (data.history.isEmpty()) Text("No transactions returned for this address.")
                            data.history.forEach { Text(it, style = MaterialTheme.typography.bodySmall) }
                        }
                    }
                }
                Text(
                    "Security: this version never asks for a seed phrase or private key. It cannot create, import, sign, send, swap, or broadcast transactions. Do not enter secrets here.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error
                )
            }
        }
    }
}

private suspend fun loadWallet(base: String, address: String): WalletSnapshot = withContext(Dispatchers.IO) {
    val normalized = base.trim().trimEnd('/')
    require(normalized.startsWith("https://", ignoreCase = true)) { "Use an HTTPS node URL. Insecure HTTP is blocked." }
    require(address.matches(Regex("^btc[0-9a-fA-F]{64}$"))) { "Address must be btc followed by 64 hexadecimal characters." }

    val identity = JSONObject(get("$normalized/api/v1/network/identity"))
    require(identity.optString("chain_id") == "btc-mainnet-v10") { "Wrong network: node is not btc-mainnet-v10." }
    require(identity.optString("address_prefix") == "btc") { "Unexpected Mainnet address prefix." }

    val encoded = URLEncoder.encode(address, Charsets.UTF_8.name())
    val balance = JSONObject(get("$normalized/api/v1/wallet/balance?address=$encoded"))
    require(balance.optString("network_id") == "btc-mainnet-v10") { "Balance endpoint returned a different network." }
    val history = JSONObject(get("$normalized/api/v1/wallet/history?address=$encoded"))
    val txs = history.optJSONArray("transactions")
    val items = mutableListOf<String>()
    if (txs != null) {
        for (i in 0 until minOf(txs.length(), 12)) {
            val tx = txs.optJSONObject(i) ?: continue
            val id = tx.optString("txid", tx.optString("id", "transaction"))
            val status = tx.optString("status", "recorded")
            items += "$status · $id"
        }
    }

    WalletSnapshot(
        networkStatus = identity.optString("network_status", "unknown"),
        height = balance.optLong("height", identity.optLong("height", 0)),
        confirmed = btc(balance.optLong("confirmed_balance_satoshi", balance.optLong("balance_satoshi", 0))),
        spendable = btc(balance.optLong("spendable_balance_satoshi", 0)),
        pendingReceived = btc(balance.optLong("pending_received_satoshi", 0)),
        pendingSpent = btc(balance.optLong("pending_spent_satoshi", 0)),
        history = items
    )
}

private fun get(address: String): String {
    val connection = URL(address).openConnection() as HttpURLConnection
    connection.requestMethod = "GET"
    connection.connectTimeout = 10_000
    connection.readTimeout = 15_000
    connection.setRequestProperty("Accept", "application/json")
    connection.setRequestProperty("Cache-Control", "no-store")
    try {
        val code = connection.responseCode
        val stream = if (code in 200..299) connection.inputStream else connection.errorStream
        val body = stream.bufferedReader(Charsets.UTF_8).use { it.readText() }
        if (code !in 200..299) throw IllegalStateException("Node returned HTTP $code: " + body.take(180))
        return body
    } finally {
        connection.disconnect()
    }
}

private fun btc(satoshis: Long): String =
    BigDecimal.valueOf(satoshis).divide(BigDecimal("100000000"), 8, RoundingMode.DOWN).toPlainString()
