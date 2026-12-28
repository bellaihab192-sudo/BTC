package org.bitcoinmainnet.wallet

import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.ViewGroup
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import org.json.JSONArray
import java.util.concurrent.Executors

class MainActivity : Activity() {
    private val signer by lazy { AndroidKeystoreEd25519Signer() }
    private val importer by lazy { LegacyWalletImporter() }
    private val executor = Executors.newSingleThreadExecutor()
    private val mainHandler = Handler(Looper.getMainLooper())
    private var receiveAddress: String? = null
    private lateinit var status: TextView
    private lateinit var apiUrl: EditText
    private lateinit var walletReadout: TextView
    private lateinit var refreshButton: Button
    private lateinit var createWalletButton: Button
    private lateinit var importWalletButton: Button
    private lateinit var copyAddressButton: Button
    private val refreshTicker = object : Runnable {
        override fun run() {
            if (receiveAddress != null && refreshButton.isEnabled) refreshWallet()
            mainHandler.postDelayed(this, REFRESH_INTERVAL_MS)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val scroll = ScrollView(this)
        val layout = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(40, 48, 40, 40)
        }
        scroll.addView(layout, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)
        layout.addView(TextView(this).apply {
            text = "Bitcoin Mainnet Wallet"
            textSize = 25f
        })
        layout.addView(TextView(this).apply {
            text = "Network: Bitcoin Mainnet V31 (read-only)"
            textSize = 16f
        })
        status = TextView(this).apply {
            text = "No wallet key created on this device."
            textSize = 15f
        }
        layout.addView(status)

        copyAddressButton = Button(this).apply {
            text = "Copy receive address"
            isEnabled = false
            setOnClickListener {
                val address = receiveAddress ?: return@setOnClickListener
                val clipboard = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                clipboard.setPrimaryClip(ClipData.newPlainText("Bitcoin Mainnet receive address", address))
                Toast.makeText(this@MainActivity, "Receive address copied", Toast.LENGTH_SHORT).show()
            }
        }
        createWalletButton = Button(this).apply {
            text = "Create device-protected wallet"
            setOnClickListener {
                if (importer.hasImportedWallet(this@MainActivity)) {
                    status.text = "An imported V31 wallet already exists. A second wallet will not be created."
                    return@setOnClickListener
                }
                isEnabled = false
                status.text = "Creating device-protected wallet…"
                executor.execute {
                    try {
                        val identity = signer.createOrLoadIdentity(this@MainActivity)
                        mainHandler.post {
                            if (!isFinishing && !isDestroyed) {
                                showIdentity(identity, status, copyAddressButton)
                                isEnabled = true
                            }
                        }
                    } catch (error: Exception) {
                        mainHandler.post {
                            if (!isFinishing && !isDestroyed) {
                                status.text = "Wallet unavailable: ${error.message ?: "Ed25519 Android Keystore unsupported"}. Signing remains disabled."
                                isEnabled = true
                            }
                        }
                    }
                }
            }
        }
        layout.addView(createWalletButton, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)
        importWalletButton = Button(this).apply {
            text = "Import existing V31 wallet file"
            setOnClickListener {
                if (receiveAddress != null || signer.hasIdentity(this@MainActivity) || importer.hasImportedWallet(this@MainActivity)) {
                    status.text = "A wallet already exists on this device. Import cannot overwrite it."
                    return@setOnClickListener
                }
                val picker = Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
                    addCategory(Intent.CATEGORY_OPENABLE)
                    type = "application/json"
                }
                startActivityForResult(picker, REQUEST_IMPORT_WALLET)
            }
        }
        layout.addView(importWalletButton, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)
        layout.addView(copyAddressButton, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)

        layout.addView(TextView(this).apply {
            text = "Read-only Mainnet node URL (HTTPS)"
            textSize = 14f
        })
        apiUrl = EditText(this).apply {
            // Previously supplied Railway Mainnet observer host; wallet endpoints still require live verification.
            setText("https://btc-mainnet-node-mainnet.up.railway.app")
            hint = "https://your-mainnet-node.example"
            setSingleLine(true)
            inputType = android.text.InputType.TYPE_CLASS_TEXT or android.text.InputType.TYPE_TEXT_VARIATION_URI
        }
        layout.addView(apiUrl, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)
        refreshButton = Button(this).apply {
            text = "Refresh Mainnet balance, UTXOs and history"
            isEnabled = false
            setOnClickListener { refreshWallet() }
        }
        layout.addView(refreshButton, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)
        walletReadout = TextView(this).apply {
            text = "No Mainnet data loaded. Enter the HTTPS node URL and refresh after creating/loading the wallet."
            textSize = 14f
        }
        layout.addView(walletReadout)

        layout.addView(TextView(this).apply {
            text = "This app only reads network identity, wallet balance, UTXOs and transaction history. It has no transaction submission or broadcast action. Recovery and reviewed transaction signing are not yet available."
            textSize = 13f
        })
        setContentView(scroll)

        // Restore an existing public identity off the UI thread; never silently create a key.
        createWalletButton.isEnabled = false
        importWalletButton.isEnabled = false
        executor.execute {
            try {
                val deviceIdentity = if (signer.hasIdentity(this@MainActivity)) signer.loadIdentity(this@MainActivity) else null
                val importedIdentity = if (deviceIdentity == null && importer.hasImportedWallet(this)) {
                    importer.loadImportedIdentity(this)
                } else null
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        when {
                            deviceIdentity != null -> {
                                showIdentity(deviceIdentity, status, copyAddressButton)
                                createWalletButton.isEnabled = false
                                importWalletButton.isEnabled = false
                            }
                            importedIdentity != null -> {
                                showImportedIdentity(importedIdentity, status, copyAddressButton)
                                createWalletButton.isEnabled = false
                                importWalletButton.isEnabled = false
                            }
                            else -> {
                                createWalletButton.isEnabled = true
                                importWalletButton.isEnabled = true
                            }
                        }
                    }
                }
            } catch (error: Exception) {
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        status.text = "Existing wallet could not be loaded: ${error.message ?: "Keystore error"}. No replacement key was created."
                        createWalletButton.isEnabled = false
                        importWalletButton.isEnabled = false
                    }
                }
            }
        }
    }

    @Deprecated("Use Activity Result APIs when migrating the minimum Android dependency set")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode != REQUEST_IMPORT_WALLET || resultCode != RESULT_OK) return
        val uri: Uri = data?.data ?: run {
            Toast.makeText(this, "No wallet file selected", Toast.LENGTH_SHORT).show()
            return
        }
        status.text = "Validating V31 wallet file and encrypting it locally…"
        executor.execute {
            try {
                val identity = importer.importLegacy(uri, contentResolver, this, signer.hasIdentity(this@MainActivity))
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        showImportedIdentity(identity, status, copyAddressButton)
                        createWalletButton.isEnabled = false
                        importWalletButton.isEnabled = false
                        status.append("\nPrivate key is encrypted with an Android Keystore AES-256-GCM key. No key material was uploaded.")
                    }
                }
            } catch (error: Exception) {
                mainHandler.post {
                    if (!isFinishing && !isDestroyed) {
                        status.text = "Wallet import rejected: ${error.message ?: "validation or encryption failed"}. Existing wallet data was not replaced."
                    }
                }
            }
        }
    }

    private fun showImportedIdentity(
        identity: LegacyWalletImporter.ImportedIdentity,
        status: TextView,
        copyAddress: Button
    ) {
        receiveAddress = identity.address
        copyAddress.isEnabled = true
        refreshButton.isEnabled = true
        status.text = "Existing V31 wallet imported and encrypted on this device.\nReceive address:\n${identity.address}\n\nPublic key:\n${identity.publicKeyHex}\n\nPrivate key remains encrypted locally. Transaction signing and broadcast are not enabled."
    }

    override fun onResume() {
        super.onResume()
        mainHandler.removeCallbacks(refreshTicker)
        mainHandler.postDelayed(refreshTicker, REFRESH_INTERVAL_MS)
    }

    override fun onPause() {
        mainHandler.removeCallbacks(refreshTicker)
        super.onPause()
    }

    private fun refreshWallet() {
        val address = receiveAddress ?: return
        val url = apiUrl.text.toString().trim()
        refreshButton.isEnabled = false
        walletReadout.text = "Reading V31 Mainnet…"
        executor.execute {
            try {
                val snapshot = MainnetReadOnlyApi(url).readWallet(address)
                val balance = snapshot.balance
                val confirmed = balance.optLong("confirmed_balance_satoshi")
                val projected = balance.optLong("projected_balance_satoshi", confirmed)
                val unconfirmed = projected - confirmed
                val utxos = balance.optJSONArray("utxos") ?: JSONArray()
                val spendable = balance.optLong("spendable_balance_satoshi")
                val pendingReceived = balance.optLong("pending_received_satoshi")
                val pendingSpent = balance.optLong("pending_spent_satoshi")
                val transactions = snapshot.history.optJSONArray("transactions") ?: JSONArray()
                val height = balance.optLong("height")
                val report = buildString {
                    append("Verified network: ${snapshot.identity.optString("chain_id")}\n")
                    append("Confirmed: ${btc(confirmed)} BTC\n")
                    append("Unconfirmed net change: ${btc(unconfirmed)} BTC\n")
                    append("Projected total: ${btc(projected)} BTC\n")
                    append("Pending received: ${btc(pendingReceived)} BTC\n")
                    append("Pending spent: ${btc(pendingSpent)} BTC\n")
                    append("Spendable (node-reported): ${btc(spendable)} BTC\n")
                    append("UTXOs: ${utxos.length()} (full node-reported set)\n")
                    for (i in 0 until minOf(utxos.length(), 8)) {
                        val item = utxos.optJSONObject(i) ?: continue
                        val outpoint = item.optJSONObject("outpoint")
                        val output = item.optJSONObject("output")
                        append("  • ${outpoint?.optString("txid")?.take(12)}…:${outpoint?.optInt("index")} ")
                        append("${btc(output?.optLong("value") ?: 0L)} BTC")
                        if (item.optBoolean("coinbase")) append(" (coinbase, height ${item.optLong("height")})")
                        append("\n")
                    }
                    append("Transactions in history: ${transactions.length()}\n")
                    for (i in 0 until minOf(transactions.length(), 8)) {
                        val tx = transactions.optJSONObject(i) ?: continue
                        val txid = tx.optString("txid", "transaction")
                        append("  • ${txid.take(16)}… ${tx.optString("status", "recorded")}")
                        val confirmations = tx.optLong("confirmations")
                        if (confirmations > 0) append(" ($confirmations conf.)")
                        append("\n")
                        append("    Sent ${btc(tx.optLong("sent_satoshi"))} BTC · ")
                        append("Received ${btc(tx.optLong("received_satoshi"))} BTC · ")
                        append("Fee ${btc(tx.optLong("fee_satoshi"))} BTC\n")
                    }
                    append("Mainnet height: $height\n")
                    append("\nRead-only connection successful. No transaction was signed or broadcast.")
                }
                mainHandler.post {
                    walletReadout.text = report
                    refreshButton.isEnabled = true
                }
            } catch (error: Exception) {
                mainHandler.post {
                    walletReadout.text = "Mainnet read failed: ${error.message ?: "connection error"}. No balance is being assumed."
                    refreshButton.isEnabled = true
                }
            }
        }
    }

    private fun btc(satoshi: Long): String = String.format(java.util.Locale.US, "%.8f", satoshi / 100_000_000.0)

    private companion object {
        const val REFRESH_INTERVAL_MS = 30_000L
        const val REQUEST_IMPORT_WALLET = 3101
    }

    private fun showIdentity(
        identity: AndroidKeystoreEd25519Signer.Identity,
        status: TextView,
        copyAddress: Button
    ) {
        receiveAddress = identity.address
        copyAddress.isEnabled = true
        refreshButton.isEnabled = true
        status.text = "Wallet key available in Android Keystore.\nReceive address:\n${identity.address}\n\nPublic key:\n${identity.publicKeyHex}\n\nRecovery export is not implemented. Do not uninstall the app or reset this device if you need this key."
    }

    override fun onDestroy() {
        executor.shutdownNow()
        super.onDestroy()
    }
}
