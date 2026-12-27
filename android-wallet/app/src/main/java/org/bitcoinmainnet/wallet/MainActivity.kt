package org.bitcoinmainnet.wallet

import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.os.Bundle
import android.view.ViewGroup
import android.widget.Button
import android.widget.LinearLayout
import android.widget.TextView
import android.widget.Toast

class MainActivity : Activity() {
    private val signer by lazy { AndroidKeystoreEd25519Signer() }
    private var receiveAddress: String? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val layout = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(40, 56, 40, 40)
        }
        layout.addView(TextView(this).apply {
            text = "Bitcoin Mainnet Wallet"
            textSize = 25f
        })
        layout.addView(TextView(this).apply {
            text = "Network: btc-mainnet-v10"
            textSize = 16f
        })
        val status = TextView(this).apply {
            text = "No wallet key created on this device."
            textSize = 15f
        }
        layout.addView(status)

        val copyAddress = Button(this).apply {
            text = "Copy receive address"
            isEnabled = false
            setOnClickListener {
                val address = receiveAddress ?: return@setOnClickListener
                val clipboard = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                clipboard.setPrimaryClip(ClipData.newPlainText("Bitcoin Mainnet receive address", address))
                Toast.makeText(this@MainActivity, "Receive address copied", Toast.LENGTH_SHORT).show()
            }
        }

        val create = Button(this).apply {
            text = "Create device-protected wallet"
            setOnClickListener {
                isEnabled = false
                try {
                    showIdentity(signer.createOrLoadIdentity(), status, copyAddress)
                } catch (error: Exception) {
                    status.text = "Wallet unavailable: ${error.message ?: "Ed25519 Android Keystore unsupported"}. Signing remains disabled."
                } finally {
                    isEnabled = true
                }
            }
        }
        layout.addView(create, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)
        layout.addView(copyAddress, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)
        layout.addView(TextView(this).apply {
            text = "Receive-address display and clipboard copy only. No balance lookup or payment confirmation is provided. Mainnet transaction broadcast is disabled; recovery and reviewed transaction signing are not yet available."
            textSize = 14f
        })
        setContentView(layout)

        // Restore the public identity from the device Keystore after app relaunch.
        // This loads an existing key only; it never silently creates one.
        try {
            if (signer.hasIdentity()) showIdentity(signer.loadIdentity(), status, copyAddress)
        } catch (error: Exception) {
            status.text = "Existing wallet key cannot be loaded: ${error.message ?: "Keystore error"}. No replacement key was created."
        }
    }

    private fun showIdentity(
        identity: AndroidKeystoreEd25519Signer.Identity,
        status: TextView,
        copyAddress: Button
    ) {
        receiveAddress = identity.address
        copyAddress.isEnabled = true
        status.text = "Wallet key available in Android Keystore.\nReceive address:\n${identity.address}\n\nPublic key:\n${identity.publicKeyHex}\n\nRecovery export is not implemented. Do not uninstall the app or reset this device if you need this key."
    }
}
