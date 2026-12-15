# BTC Mainnet EVM Chain ID proposal

Status: PROPOSED — NOT REGISTERED, NOT ACTIVE, NOT A PRODUCTION CONFIGURATION.

- Network identity: `btc-mainnet-v10`
- Proposed EIP-155 Chain ID (decimal): `5166209612270028405`
- Proposed Chain ID (hex): `0x47b2104546904675`
- Candidate derivation: SHA-256 of the fixed namespace string
  `BTC-mainnet-v10|EVM|chain-id|production`; take the low 64 bits and clear
  the sign bit. This makes the candidate reproducible, not globally reserved.

## Required before calling this the real Chain ID

1. Check the exact decimal ID against the live ethereum-lists/chains registry.
2. Submit and obtain acceptance of a registry entry; the registry assigns IDs
   first-come-first-served and rejects collisions.
3. Freeze this ID in the reviewed production consensus profile and every
   validator/client configuration. EIP-155 signatures must be checked against it.
4. Wire the profile into Bitcoin block validation, canonical state publication,
   P2P replay, durable restart and reorg recovery; verify `eth_chainId` returns
   this exact value from the production RPC.
5. Complete end-to-end mainnet tests before activation.

This proposal does not change Genesis, balances, Bitcoin consensus, production
configuration, RPC behavior, trading, withdrawals, or deployment. The existing
fail-closed EVM block guard must remain until the full consensus integration
passes review and tests.
