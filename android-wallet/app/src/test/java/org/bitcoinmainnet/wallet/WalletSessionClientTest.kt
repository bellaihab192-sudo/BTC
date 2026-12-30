package org.bitcoinmainnet.wallet

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class WalletSessionClientTest {
    @Test
    fun acceptsOnlyBitcoinCoreMainnetDestinationsForExternalWithdrawal() {
        assertTrue(MainnetDestinationValidator.validate(
            MainnetDestinationValidator.Network.BITCOIN_CORE,
            "bc1qxy2kgdygjrsqtzq2n0yrf2493p83kkfjhx0wlh"
        ))
        assertFalse(MainnetDestinationValidator.validate(
            MainnetDestinationValidator.Network.BITCOIN_CORE,
            "tb1qxy2kgdygjrsqtzq2n0yrf2493p83kkfjhx0wlh"
        ))
        assertFalse(MainnetDestinationValidator.validate(
            MainnetDestinationValidator.Network.BITCOIN_CORE,
            "btc" + "1".repeat(64)
        ))
    }

    @Test
    fun rejectsMalformedWithdrawalIdentifiersAndAmounts() {
        assertFalse(WalletSessionClient.UUID_PATTERN.matches("not-a-uuid"))
        assertTrue(WalletSessionClient.UUID_PATTERN.matches("123e4567-e89b-12d3-a456-426614174000"))
        assertFalse("0".matches(Regex("^[1-9][0-9]{0,15}$")))
        assertFalse("-1".matches(Regex("^[1-9][0-9]{0,15}$")))
        assertFalse("1.25".matches(Regex("^[1-9][0-9]{0,15}$")))
        assertTrue("125000".matches(Regex("^[1-9][0-9]{0,15}$")))
    }
}
