package org.bitcoinmainnet.wallet

import org.junit.Assert.assertNotNull
import org.junit.Assert.fail
import org.junit.Test

class MainnetReadOnlyApiConfigTest {
    @Test fun acceptsHttpsNodeUrl() {
        assertNotNull(MainnetReadOnlyApi("https://node.example"))
    }

    @Test fun rejectsPlainHttpNodeUrl() {
        try {
            MainnetReadOnlyApi("http://node.example")
            fail("Plain HTTP must never be accepted for Mainnet wallet reads")
        } catch (_: IllegalArgumentException) {
            // Expected: wallet identity and balance must be protected in transit.
        }
    }

    @Test fun rejectsCredentialsEmbeddedInNodeUrl() {
        try {
            MainnetReadOnlyApi("https://wallet:secret@node.example")
            fail("Credentials embedded in a node URL must be rejected")
        } catch (_: IllegalArgumentException) {
            // Expected: secrets must not be placed in URL strings.
        }
    }
}
