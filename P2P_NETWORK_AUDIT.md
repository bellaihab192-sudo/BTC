# P2P Network Audit — 2026-12-12

## Scope

This is an operational audit of the currently deployed Railway candidate node. It is not a consensus or cryptographic security audit.

## Verified deployment facts

- Railway service: `btc-testnet`.
- Latest deployment inspected: `373c0115-5256-4ee1-96a9-d3fffcaee2fb`, status `SUCCESS`.
- Runtime command: `./btc-node -data /data -listen 0.0.0.0:8338 -rpc 0.0.0.0:8080`.
- Persistent data volume is mounted at `/data`.
- The service has no Railway-generated/custom HTTP domain and no configured TCP proxy.
- The runtime command contains no explicit `-peer` argument.
- Sampled Railway network-flow logs show traffic to/from TCP 8080 (RPC/API). No TCP 8338 flow was present in the sampled records. This is not proof that no connection ever occurred; it means P2P connectivity has not been demonstrated by the available evidence.

## Current conclusion

The node process binds a P2P listener on port 8338, but a listener is not evidence of a reachable or peered public network. Do not advertise this candidate as a public, multi-node network until peer connectivity and chain synchronization are demonstrated.

## Safe next verification sequence

1. Inspect the exact P2P implementation and its startup wiring from the deployed source bundle.
2. Confirm peer handshake identity includes the expected network/genesis identifier.
3. Confirm message framing, maximum message sizes, read/write deadlines, connection limits, and peer rate limits.
4. Confirm received blocks are fully consensus-validated before canonical-chain adoption.
5. Confirm cumulative-work fork choice, reorganization handling, and mempool reconciliation under competing branches.
6. Add authenticated/allowlisted private peer connectivity for a two-node staging test; do not expose RPC publicly.
7. Verify both nodes report each other as peers, exchange a signed transaction, propagate a block, converge on the same height and tip, and recover from a controlled disconnect/reconnect.
8. Run malformed-message, oversized-message, duplicate-transaction, replay, invalid-block, and reorg tests.
9. Only after review, consider a restricted public P2P endpoint with explicit connection and DoS controls.

## Release gate

- [ ] Source-level P2P audit completed against the exact deployed archive.
- [ ] Two-node private staging test passed.
- [ ] Peer count and peer identities observable through a read-only diagnostic endpoint.
- [ ] Block and transaction propagation verified in both directions.
- [ ] Disconnect/reconnect and reorganization tests passed.
- [ ] RPC remains private and authenticated.
- [ ] Independent networking/consensus review completed.

No production configuration was changed as part of this audit.
