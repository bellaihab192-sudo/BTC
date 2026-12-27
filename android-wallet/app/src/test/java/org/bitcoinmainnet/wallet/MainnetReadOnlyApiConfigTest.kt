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

    @Test fun rejectsQueryAndFragmentInNodeBaseUrl() {
        for (url in listOf("https://node.example?token=secret", "https://node.example/#wallet")) {
            try {
                MainnetReadOnlyApi(url)
                fail("Query and fragment components must not be accepted in the API base URL")
            } catch (_: IllegalArgumentException) {
                // Expected: API paths must be appended to a clean origin.
            }
        }
    }

    @Test fun rejectsBaseUrlWithPath() {
        try {
            MainnetReadOnlyApi("https://node.example/api")
            fail("The node URL must be an origin; API paths are added by the client")
        } catch (_: IllegalArgumentException) {
            // Expected: avoid silently duplicating or redirecting API paths.
        }
    }

    @Test fun rejectsMalformedHttpsAuthority() {
        try {
            MainnetReadOnlyApi("https://")
            fail("An HTTPS scheme without a host is not a valid node URL")
        } catch (_: IllegalArgumentException) {
            // Expected: a real host is required.
        }
    }
}
