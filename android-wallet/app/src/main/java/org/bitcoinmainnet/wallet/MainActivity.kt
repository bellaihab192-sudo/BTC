package org.bitcoinmainnet.wallet

import android.app.Activity
import android.os.Bundle
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.widget.LinearLayout
import android.widget.TextView
import java.security.KeyPairGenerator
import java.security.KeyStore

class MainActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val status = keystoreStatus()
        val layout = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(40, 56, 40, 40)
            addView(TextView(context).apply {
                text = "Bitcoin Mainnet Wallet"
                textSize = 25f
            })
            addView(TextView(context).apply {
                text = "Network: btc-mainnet-v10"
                textSize = 16f
            })
            addView(TextView(context).apply {
                text = status
                textSize = 15f
            })
            addView(TextView(context).apply {
                text = "Wallet creation, recovery, signing and broadcast are not enabled in this security foundation build."
                textSize = 14f
            })
        }
        setContentView(layout)
    }

    private fun keystoreStatus(): String {
        val alias = "btc-mainnet-ed25519-capability-probe"
        return try {
            val generator = KeyPairGenerator.getInstance("Ed25519", "AndroidKeyStore")
            generator.initialize(
                KeyGenParameterSpec.Builder(
                    alias,
                    KeyProperties.PURPOSE_SIGN or KeyProperties.PURPOSE_VERIFY
                ).setDigests(KeyProperties.DIGEST_NONE).build()
            )
            generator.generateKeyPair()
            KeyStore.getInstance("AndroidKeyStore").apply {
                load(null)
                deleteEntry(alias)
            }
            "Ed25519 Android Keystore capability probe passed. This does not yet prove V31 signing compatibility."
        } catch (_: Exception) {
            "Ed25519 Android Keystore is unavailable or unsupported on this device. Signing is disabled."
        }
    }
}
