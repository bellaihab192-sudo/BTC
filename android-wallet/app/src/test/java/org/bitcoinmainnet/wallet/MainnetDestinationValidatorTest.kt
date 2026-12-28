package org.bitcoinmainnet.wallet

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MainnetDestinationValidatorTest {
    @Test
    fun validatesBitcoinCoreMainnetBase58CheckAddresses() {
        assertTrue(MainnetDestinationValidator.validate(
            MainnetDestinationValidator.Network.BITCOIN_CORE,
            "1BoatSLRHtKNngkdXEeobR76b53LETtpyT"
        ))
        assertTrue(MainnetDestinationValidator.validate(
            MainnetDestinationValidator.Network.BITCOIN_CORE,
            "3J98t1WpEZ73CNmQviecrnyiWrnqRhWNLy"
        ))
        assertFalse(MainnetDestinationValidator.validate(
            MainnetDestinationValidator.Network.BITCOIN_CORE,
            "1BoatSLRHtKNngkdXEeobR76b53LETtpyU"
        ))
    }

    @Test
    fun rejectsV31AddressOnBitcoinCoreAndBitcoinAddressOnV31() {
        val v31 = "btc" + "1".repeat(64)
        assertTrue(MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.V31_BTC, v31))
        assertFalse(MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.BITCOIN_CORE, v31))
        assertFalse(MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.V31_BTC, "1BoatSLRHtKNngkdXEeobR76b53LETtpyT"))
    }

    @Test
    fun requiresExplicitEvmNetworkAndChecksMixedCaseChecksum() {
        val checksumAddress = "0x52908400098527886E0F7030069857D2E4169EE7"
        assertTrue(MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.ETHEREUM, checksumAddress))
        assertTrue(MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.BNB_SMART_CHAIN, checksumAddress))
        assertTrue(MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.ETHEREUM, checksumAddress.lowercase()))
        assertFalse(MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.ETHEREUM, "0x52908400098527886E0F7030069857D2E4169Ee7"))
    }

    @Test
    fun rejectsWrongNetworkPrefixesAndMalformedAddresses() {
        assertFalse(MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.BITCOIN_CORE, "tb1qexample"))
        assertFalse(MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.ETHEREUM, "0x1234"))
        assertFalse(MainnetDestinationValidator.validate(MainnetDestinationValidator.Network.BNB_SMART_CHAIN, "btc" + "a".repeat(64)))
    }
}
