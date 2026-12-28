package org.bitcoinmainnet.wallet

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class BitcoinCoreScriptTemplateTest {
    @Test
    fun createsStandardP2pkhScriptPubKeyFromMainnetAddress() {
        val script = BitcoinCoreScriptTemplate.destination("1BoatSLRHtKNngkdXEeobR76b53LETtpyT")
        assertEquals(BitcoinCoreScriptTemplate.OutputType.P2PKH, script.type)
        assertEquals(
            "76a9147680adec8eabcabac676be9e83854ade0bd22cdb88ac",
            script.hex
        )
    }

    @Test
    fun createsStandardP2shScriptPubKeyFromMainnetAddress() {
        val script = BitcoinCoreScriptTemplate.destination("3J98t1WpEZ73CNmQviecrnyiWrnqRhWNLy")
        assertEquals(BitcoinCoreScriptTemplate.OutputType.P2SH, script.type)
        assertEquals(
            "a914b472a266d0bd89c13706a4132ccfb16f7c3b9fcb87",
            script.hex
        )
    }

    @Test
    fun returnsConservativeVbytesOnlyForSupportedSpendTemplates() {
        assertEquals(148, BitcoinCoreScriptTemplate.standardInputVbytes(
            BitcoinCoreScriptTemplate.OutputType.P2PKH
        ))
        assertEquals(180, BitcoinCoreScriptTemplate.standardInputVbytes(
            BitcoinCoreScriptTemplate.OutputType.P2PKH, compressedPublicKey = false
        ))
        assertEquals(68, BitcoinCoreScriptTemplate.standardInputVbytes(
            BitcoinCoreScriptTemplate.OutputType.P2WPKH
        ))
        assertEquals(58, BitcoinCoreScriptTemplate.standardInputVbytes(
            BitcoinCoreScriptTemplate.OutputType.P2TR
        ))
        assertThrows(IllegalArgumentException::class.java) {
            BitcoinCoreScriptTemplate.standardInputVbytes(BitcoinCoreScriptTemplate.OutputType.P2SH)
        }
        assertThrows(IllegalArgumentException::class.java) {
            BitcoinCoreScriptTemplate.standardInputVbytes(BitcoinCoreScriptTemplate.OutputType.P2WSH)
        }
    }

    @Test
    fun rejectsNonMainnetOrInvalidDestination() {
        assertThrows(IllegalArgumentException::class.java) {
            BitcoinCoreScriptTemplate.destination("mipcBbFg9gMiCh81Kj8tqqdgoZub1ZJRfn")
        }
        assertThrows(IllegalArgumentException::class.java) {
            BitcoinCoreScriptTemplate.destination("1BoatSLRHtKNngkdXEeobR76b53LETtpyU")
        }
    }
}
