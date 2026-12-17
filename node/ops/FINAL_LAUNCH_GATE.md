# Bitcoin BTC V10 — Final launch gate

## Decision

**NO-GO for public mainnet and real-value public testnet.** The current repository is
an auditable development candidate, not a production blockchain release. No public
network has been deployed by this package.

## Verified release identity

- Network ID: `btc-mainnet-v10`
- Native asset: `btc:native` (`BTC`, 8 decimals)
- Address prefix: `btc`
- Candidate genesis hash: `bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31`
- Candidate manifest: `network/mainnet-candidate.json`

The V10 manifest, consensus constant and genesis unit test must remain byte-for-byte
consistent. The 5,000,000 BTC Genesis reserve is part of the candidate consensus and
counts toward the 21,000,000 BTC hard cap. Any consensus change requires a new
candidate review and fresh genesis.

## Blocking items

1. Freeze and independently review consensus, reward, timestamps, retargeting,
   mempool policy, fork choice and reorganization behavior.
2. Harden P2P against malformed/oversized messages, untrusted peers, connection
   floods, replay, resource exhaustion and invalid chain snapshots.
3. Add RPC authentication, authorization, rate limits, request-size limits and
   separation between public read APIs and privileged mutation routes.
4. Complete crash-safe persistence, durable mempool, backup/restore and reorg tests.
5. Audit wallet generation, encrypted backup, recovery and transaction signing.
6. Complete independent cryptography, consensus, wallet, P2P and application audits.
7. Run a multi-operator public testnet soak with monitoring and incident response.
8. Conduct a reproducible genesis ceremony and publish immutable network parameters.
9. Implement and audit every external-chain verifier/bridge or atomic-swap adapter.
10. Prove funded reserves on-chain and test pause, insolvency, replay and reorg cases.
11. Establish independent operators, governance, upgrade policy and emergency keys.
12. Provision a real host, persistent storage, DNS/TLS, monitoring, backups and
    documented operator access. These are external prerequisites, not source files.

## Exposure policy

Do not expose the current P2P or HTTP RPC ports to the public internet. The HTTP
server includes mutation endpoints without authentication; the P2P protocol remains
experimental. The existing Compose profile binds both host ports to loopback only.
Keep it that way until the relevant security gates are closed.

## Liquidity statement

Native reserve UTXOs, when present, are chain state and can be audited by the node.
They do not imply a functioning exchange, external token custody, or available
cross-chain liquidity. Do not accept customer funds or publish unsupported markets.
