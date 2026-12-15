# BTC Mainnet EVM Chain ID proposal

Status: PROPOSED — NOT REGISTERED, NOT ACTIVE, NOT A PRODUCTION CONFIGURATION.

- Network identity: `btc-mainnet-v10`
- Proposed EIP-155 Chain ID (decimal): `5166209612270028405`
- Proposed Chain ID (hex): `0x47b2104546904675`
- Candidate derivation: SHA-256 of the fixed namespace string
  `BTC-mainnet-v10|EVM|chain-id|production`; take the low 64 bits and clear
  the sign bit. This makes the candidate reproducible, not globally reserved.

## Registry check (2026-12-15)

The official `ethereum-lists/chains` repository was checked through GitHub:
- The known Ethereum entry at `_data/chains/eip155-1.json` was fetched to
  confirm the repository path and filename convention.
- The candidate path
  `_data/chains/eip155-5166209612270028405.json` returned HTTP 404.
- Exact-number GitHub code search in `ethereum-lists/chains` returned no
  matching file.

This is evidence that no matching entry was present in the checked repository
snapshot at the time of inspection. It is not a reservation, a global
uniqueness guarantee, or an accepted registry assignment. No registry PR has
been submitted.

## Required before calling this the real Chain ID

1. Submit a complete registry entry and obtain acceptance; the registry assigns
   IDs first-come-first-served and rejects collisions.
2. The entry must use the actual production RPC URL, website/info URL, native
   currency metadata, and explorer URL. These endpoints must exist and be
   verified; placeholders or invented URLs must not be submitted.
3. Freeze the accepted ID in the reviewed production consensus profile and
   every validator/client configuration. EIP-155 signatures must be checked
   against it.
4. Wire the profile into Bitcoin block validation, canonical state publication,
   P2P replay, durable restart and reorg recovery; verify `eth_chainId` returns
   this exact value from the production RPC.
5. Complete end-to-end mainnet tests before activation.

This proposal does not change Genesis, balances, Bitcoin consensus, production
configuration, RPC behavior, trading, withdrawals, or deployment. The existing
fail-closed EVM block guard must remain until the full consensus integration
passes review and tests.
