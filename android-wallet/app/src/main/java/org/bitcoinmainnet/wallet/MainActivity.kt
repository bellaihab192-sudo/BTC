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

        val title = TextView(this).apply {
            text = "Bitcoin Mainnet Wallet"
            textSize = 24f
        }
        val network = TextView(this).apply {
            text = "Network: btc-mainnet-v10"
            textSize = 16f
        }
        val gate = TextView(this).apply {
            text = keystoreCapabilityMessage()
            textSize = 14f
        }
        val notice = TextView(this).apply {
            text = "Security foundation only. No wallet keys, balances, signing, or transaction broadcast are enabled."
            textSize = 14f
        }
        val layout = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(32, 48, 32, 32)
            addView(title)
            addView(network)
            addView(gate)
            addView(notice)
        }
        setContentView(layout)
    }

    private fun keystoreCapabilityMessage(): String {
        val alias = "btc-mainnet-ed25519-capability-probe"
        return try {
            val generator = KeyPairGenerator.getInstance("Ed25519", "AndroidKeyStore")
            val spec = KeyGenParameterSpec.Builder(
                alias,
                KeyProperties.PURPOSE_SIGN or KeyProperties.PURPOSE_VERIFY
            ).setDigests(KeyProperties.DIGEST_NONE).build()
            generator.initialize(spec)
            generator.generateKeyPair()
            KeyStore.getInstance("AndroidKeyStore").apply {
                load(null)
                deleteEntry(alias)
            }
            "Ed25519 Keystore provider: available (capability probe only; V31 compatibility is not yet verified)."
        } catch (_: Exception) {
            "Ed25519 Keystore provider: unavailable on this device. Signing remains disabled."
        }
    }
}
