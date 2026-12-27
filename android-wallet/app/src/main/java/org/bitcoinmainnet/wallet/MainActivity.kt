package org.bitcoinmainnet.wallet

import android.app.Activity
import android.os.Bundle
import android.view.ViewGroup
import android.widget.Button
import android.widget.LinearLayout
import android.widget.TextView

class MainActivity : Activity() {
    private val signer by lazy { AndroidKeystoreEd25519Signer() }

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
        val create = Button(this).apply {
            text = "Create device-protected wallet"
            setOnClickListener {
                isEnabled = false
                try {
                    val identity = signer.createOrLoadIdentity()
                    status.text = "Wallet key available in Android Keystore.\nAddress:\n${identity.address}\n\nPublic key:\n${identity.publicKeyHex}\n\nRecovery export is not implemented. Do not uninstall the app or reset this device if you need this key."
                } catch (error: Exception) {
                    status.text = "Wallet unavailable: ${error.message ?: "Ed25519 Android Keystore unsupported"}. Signing remains disabled."
                } finally {
                    isEnabled = true
                }
            }
        }
        layout.addView(create, ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)
        layout.addView(TextView(this).apply {
            text = "Mainnet transaction broadcast is disabled. Recovery, balance synchronization and reviewed transaction signing are not yet available."
            textSize = 14f
        })
        setContentView(layout)
    }
}
