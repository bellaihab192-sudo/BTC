package org.bitcoinmainnet.wallet

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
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
import org.json.JSONArray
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
    val projected: String,
    val pendingReceived: String,
    val pendingSpent: String,
    val pendingReservedUtxos: Int,
    val coinbaseMaturity: Int,
    val spendableUtxos: List<WalletUtxo>,
    val history: List<WalletHistoryItem>
)

private data class WalletUtxo(
    val txid: String,
    val index: Long,
    val valueSats: Long,
    val coinbase: Boolean,
    val height: Long
)

private data class WalletHistoryItem(
    val txid: String,
    val status: String,
    val height: Long,
    val confirmations: Long,
    val sent: String,
    val received: String,
    val fee: String
)

@androidx.compose.runtime.Composable
private fun WalletScreen() {
    var nodeUrl by remember { mutableStateOf("") }
    var address by remember { mutableStateOf("") }
    var snapshot by remember { mutableStateOf<WalletSnapshot?>(null) }
    var message by remember { mutableStateOf("Connect to your Bitcoin Mainnet V31 node.") }
    var loading by remember { mutableStateOf(false) }
    var recipient by remember { mutableStateOf("") }
    var amount by remember { mutableStateOf("") }
    var fee by remember { mutableStateOf("0.00001000") }
    var draftReview by remember { mutableStateOf<String?>(null) }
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
                                        message = "Node data loaded. This screen is read-only."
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
                            Text("Spendable now: " + data.spendable + " BTC")
                            Text("Projected after pending: " + data.projected + " BTC")
                            Text("Pending received: " + data.pendingReceived + " BTC")
                            Text("Pending spent: " + data.pendingSpent + " BTC")
                            Text("Inputs reserved by pending transactions: " + data.pendingReservedUtxos)
                            Text("Coinbase maturity: " + data.coinbaseMaturity + " blocks")
                        }
                    }
                    Card(Modifier.fillMaxWidth()) {
                        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text("Transaction draft calculator", fontWeight = FontWeight.SemiBold)
                            Text("Estimate only. This does not build, sign, or broadcast a transaction.", style = MaterialTheme.typography.bodySmall)
                            OutlinedTextField(value = recipient, onValueChange = { recipient = it.trim(); draftReview = null }, modifier = Modifier.fillMaxWidth(), label = { Text("Recipient BTC Mainnet address") }, singleLine = true)
                            OutlinedTextField(value = amount, onValueChange = { amount = it; draftReview = null }, modifier = Modifier.fillMaxWidth(), label = { Text("Amount (BTC)") }, singleLine = true)
                            OutlinedTextField(value = fee, onValueChange = { fee = it; draftReview = null }, modifier = Modifier.fillMaxWidth(), label = { Text("Fee estimate (BTC)") }, singleLine = true)
                            Button(onClick = {
                                try {
                                    require(recipient.matches(Regex("^btc[0-9a-fA-F]{64}$"))) { "Enter a valid V31 BTC address." }
                                    val amountSats = BigDecimal(amount).movePointRight(8).setScale(0, RoundingMode.UNNECESSARY).longValueExact()
                                    val feeSats = BigDecimal(fee).movePointRight(8).setScale(0, RoundingMode.UNNECESSARY).longValueExact()
                                    require(amountSats > 0) { "Amount must be greater than zero." }
                                    require(feeSats >= 0) { "Fee cannot be negative." }
                                    require(amountSats <= Long.MAX_VALUE - feeSats) { "Amount plus fee is too large." }
                                    val required = amountSats + feeSats
                                    val selected = mutableListOf<WalletUtxo>()
                                    var selectedTotal = 0L
                                    for (utxo in data.spendableUtxos.sortedBy { it.valueSats }) {
                                        if (utxo.coinbase && (data.height + 1 < utxo.height || data.height + 1 - utxo.height < data.coinbaseMaturity)) continue
                                        require(utxo.valueSats > 0 && selectedTotal <= Long.MAX_VALUE - utxo.valueSats) { "Invalid UTXO amount." }
                                        selected += utxo
                                        selectedTotal += utxo.valueSats
                                        if (selectedTotal >= required) break
                                    }
                                    require(selectedTotal >= required) { "Available mature, unreserved UTXOs do not cover amount plus fee." }
                                    val change = selectedTotal - required
                                    val outpoints = selected.joinToString("\n") { it.txid + ":" + it.index + " = " + btc(it.valueSats) + " BTC" }
                                    draftReview = "Recipient: " + recipient + "\nAmount: " + btc(amountSats) + " BTC\nEstimated fee: " + btc(feeSats) + " BTC\nSelected inputs (" + selected.size + "):\n" + outpoints + "\nSelected total: " + btc(selectedTotal) + " BTC\nEstimated change: " + btc(change) + " BTC\nThis is a local selection preview only; no transaction is constructed or signed."
                                } catch (e: Exception) {
                                    draftReview = "Cannot prepare estimate: " + (e.message ?: "invalid amount or fee")
                                }
                            }, modifier = Modifier.fillMaxWidth()) { Text("Review estimate") }
                            draftReview?.let { Text(it, style = MaterialTheme.typography.bodySmall) }
                        }
                    }
                    Card(Modifier.fillMaxWidth()) {
                        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text("Recent activity", fontWeight = FontWeight.SemiBold)
                            if (data.history.isEmpty()) Text("No transactions returned for this address.")
                            data.history.forEach { tx ->
                                Column(verticalArrangement = Arrangement.spacedBy(3.dp)) {
                                    Text(tx.status.uppercase() + " · " + tx.txid, style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.SemiBold)
                                    if (tx.height > 0) Text("Block " + tx.height + " · " + tx.confirmations + " confirmations", style = MaterialTheme.typography.bodySmall)
                                    Text("Received " + tx.received + " BTC · Sent " + tx.sent + " BTC · Fee " + tx.fee + " BTC", style = MaterialTheme.typography.bodySmall)
                                }
                                Spacer(Modifier.height(6.dp))
                            }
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
    // These exact read-only routes are registered by V31 cmd/node/main.go.
    val balance = JSONObject(get("$normalized/api/v1/wallet/balance?address=$encoded"))
    val history = JSONObject(get("$normalized/api/v1/wallet/history?address=$encoded"))
    require(balance.optString("network_id") == "btc-mainnet-v10") { "Balance endpoint returned a different network." }
    require(history.optString("network_id") == "btc-mainnet-v10") { "History endpoint returned a different network." }

    val utxoArray = balance.optJSONArray("spendable_utxos") ?: JSONArray()
    val utxos = mutableListOf<WalletUtxo>()
    for (i in 0 until utxoArray.length()) {
        val item = utxoArray.optJSONObject(i) ?: continue
        val outpoint = item.optJSONObject("outpoint") ?: continue
        val output = item.optJSONObject("output") ?: continue
        if (output.optString("liquidity_pool_id").isNotEmpty() ||
            output.optString("amm_reserve_pool_id").isNotEmpty() ||
            output.optString("lp_token_pool_id").isNotEmpty()) continue
        utxos += WalletUtxo(
            txid = outpoint.optString("txid"),
            index = outpoint.optLong("index", -1),
            valueSats = output.optLong("value", 0),
            coinbase = item.optBoolean("coinbase", false),
            height = item.optLong("height", 0)
        )
    }
    val txs = history.optJSONArray("transactions")
    val items = mutableListOf<WalletHistoryItem>()
    if (txs != null) {
        for (i in 0 until minOf(txs.length(), 12)) {
            val tx = txs.optJSONObject(i) ?: continue
            items += WalletHistoryItem(
                txid = tx.optString("txid", "unknown"),
                status = tx.optString("status", "unknown"),
                height = tx.optLong("height", 0),
                confirmations = tx.optLong("confirmations", 0),
                sent = btc(tx.optLong("sent_satoshi", 0)),
                received = btc(tx.optLong("received_satoshi", 0)),
                fee = btc(tx.optLong("fee_satoshi", 0))
            )
        }
    }

    WalletSnapshot(
        networkStatus = identity.optString("network_status", "unknown"),
        height = balance.optLong("height", history.optLong("height", -1)),
        confirmed = btc(balance.optLong("confirmed_balance_satoshi", balance.optLong("balance_satoshi", 0))),
        spendable = btc(balance.optLong("spendable_balance_satoshi", 0)),
        projected = btc(balance.optLong("projected_balance_satoshi", balance.optLong("confirmed_balance_satoshi", 0))),
        pendingReceived = btc(balance.optLong("pending_received_satoshi", 0)),
        pendingSpent = btc(balance.optLong("pending_spent_satoshi", 0)),
        pendingReservedUtxos = balance.optInt("pending_reserved_utxos", 0),
        coinbaseMaturity = balance.optInt("coinbase_maturity", 100),
        spendableUtxos = utxos,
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
