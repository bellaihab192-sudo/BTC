# V10 candidate source and build reconciliation

Date: 2026-12-15

## Canonical identity in the complete node source

The complete build source under `node-source/final-mainnet-candidate-v10` uses the following candidate identity:

- Network ID: `btc-mainnet-v10`
- Native asset: `btc:native` (`BTC`, 8 decimals)
- Maximum supply: 21,000,000 BTC
- Initial reward: 3,809,532,887 base units
- Genesis hash: `bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31`
- Candidate reserve: 5,000,000 BTC
- Candidate status: `mainnet_genesis_v10_candidate_not_launched`
- Reserve status: `committed_to_v10_candidate_consensus_not_deployed`

The source constants, Genesis unit test, and candidate manifest agree on the V10 network ID, initial reward, and candidate Genesis hash.

## Why older identity strings remain in the snapshot

The imported source contains historical documentation from earlier milestones. In particular, its README still names candidate V9 and its older operations documents refer to V8/V28 and an earlier Genesis hash. Those historical documents are not the consensus source of truth and must not be used to configure wallets or external platforms. This reconciliation note supersedes those stale identity summaries. No consensus file was edited to make the documentation appear consistent.

The root-level Go files in the repository are also not the node module compiled by the production Dockerfile. The Dockerfile now copies and builds only the complete pinned source tree described below.

## Source provenance

The complete source tree was recreated by applying the same overlays used by the former Docker build:

- GROSS CHAIN observer synchronization and journal wiring
- Official website root page and embedded wallet/swap pages
- Canonical AMM quote handler
- Bitcoin Mainnet RPC client and wallet UI overlay
- V31 P2P implementation and TCP integration test

The base archive-derived source snapshot remains separately preserved at `node-source/reviewed-mainnet-candidate-v10`. The final build source is at `node-source/final-mainnet-candidate-v10`.

Final source tree SHA-256 after adding the process-restart/reorg integration test:

`e8317b1283d6eaebbf67f8a491cc842ade465eb61f9f7fa177c41568424a9b1b`

The corresponding artifact is GitHub Actions run `49457720079`, artifact ID `16840746597`. Its provenance file records the base snapshot, recipe commit, and applied overlays. The import workflow checked the original 70-file build snapshot and exact tree digest before committing it. A 71st file, `cmd/node/main_restart_test.go`, was then added as a separate test-only overlay and included in the updated source lock.

## Build and test evidence

- `go test ./...` passed on the complete materialized source.
- `go build -trimpath -ldflags='-s -w' ./cmd/node` passed.
- The P2P TCP integration test `TestTwoIndependentNodesSynchronizeAndPropagateBlock` covers handshake, initial sync, block announcement/adoption, and transaction relay between two independent in-process nodes over TCP.
- `TestTwoProcessSyncReorgAndRestart` launches two independent node OS processes, synchronizes the second to the first node's heavier branch, verifies the reorged chain was saved, stops the second process, and starts it again with the same data directory; the canonical tip is preserved.
- The root Dockerfile now builds directly from `node-source/final-mainnet-candidate-v10`; it runs the full Go test suite before compiling the node.
- CI build and observer workflows are configured to verify/build this pinned source without deploying it.

These checks do not prove live synchronization between the two Railway services, crash-during-write recovery, adversarial reorganization safety, production RPC authorization configuration, or a public mainnet launch.

## Explicit launch blockers

- Candidate status remains not launched; the candidate reserve is not deployed in canonical Genesis.
- Mining remains locked until the exact 5,000,000 BTC Genesis reserve output is present and verified.
- Do not expose public RPC without a non-empty `RPC_AUTH_TOKEN` and an independent review of public routes and permissions.
- The current EVM work is architectural/specification and envelope-type groundwork only. There is no complete EVM interpreter, canonical EVM state, consensus state-root integration, or approved Chain ID in this source snapshot.
- No production Railway deployment, balance change, Genesis change, mining activation, trading, or withdrawals were performed.

## Next technical gates

1. Verify the root Docker image build against the final pinned source and preserve its CI result.
2. Run two separately launched node processes with persistent data directories; test synchronization, restart/reload, reorg and state replay.
3. Review RPC route authentication and ensure the Railway runtime supplies `RPC_AUTH_TOKEN` before any deployment.
4. Reconcile historical documentation in a separate documentation-only change after independent confirmation of the candidate Genesis ceremony.
5. Continue EVM implementation only as a separate, versioned consensus feature; do not invent a Chain ID or token contract address.
