# V31 Source Provenance Audit

Date: 2026-12-15

## Scope

Read-only audit of the V31 integration baseline and its GitHub Actions evidence. No production configuration, balances, genesis parameters, Railway deployment, trading, or withdrawal settings were changed.

## Findings

1. The V31 baseline Dockerfile still extracts `bitcoin_btc_v29_final_launch_gate.zip` and applies patches before building `./cmd/node`. The checked-in root Go files are not the source tree built by that Dockerfile.
2. The source-inspection workflow on baseline commit `f4d574df615d26efda2c61b292cbaabd1a83b21d` completed successfully:
   - Workflow run: `49427923243`
   - Job: `152145112643`
   - Artifact: `btc-node-source-review` (artifact ID `16826933875`, 118,607 bytes)
   - The extracted tree contained `cmd/node/main.go`, `internal/core/types.go`, `internal/p2p/p2p.go`, `internal/store/store.go`, bridge journal and Bitcoin RPC packages, and their tests.
   - The workflow ran `go test ./...` and `go build ... ./cmd/node` and completed successfully.
3. The extracted source reported:
   - Go module: `bitcoin-core-v3`, Go 1.22.
   - `NetworkID = "btc-mainnet-v10"`.
   - `InitialReward = 3_809_532_887` base units.
   - Node status string: `mainnet_genesis_v10_candidate_not_launched`.
   - Mining handler includes a guard comment: do not mine until the 5M BTC reserve is part of canonical Genesis.
4. The checked-in root `types.go` on the same baseline reports `NetworkID = "btc-mainnet-candidate-v8"` and `InitialReward = 50 * Unit`. These are not safe to reconcile by guessing; the actual chain's genesis hash and historical state must determine the canonical parameters.
5. The extracted-source workflow artifact is available as a GitHub Actions artifact, but this audit has not imported its contents into the repository or independently calculated the archive's SHA-256. The successful build proves only that the extracted archive plus its workflow patches built in that run.
6. The source-baseline guard in PR #17 correctly fails while the Dockerfile and build/inspection workflows still refer to the legacy archive. The failure is an intentional release blocker, not a Go test failure.

## Required next steps

1. Preserve the extracted source artifact and import the exact source tree into a dedicated, reviewable branch without regenerating or editing consensus files.
2. Calculate and record SHA-256 for the exact imported source archive/tree, and record the source commit/tree provenance.
3. Compare the imported tree against the archived source, Dockerfile patch scripts, V31 P2P additions, and network manifest.
4. Reconcile NetworkID, genesis hash, reward schedule, and reserve allocation only against the canonical genesis and chain data; add regression tests that assert those exact values.
5. Change the build to compile the pinned imported source directly, then run full tests and two-node synchronization/restart/reorg conformance.
6. Keep merge, Railway deployment, mining activation, trading, and withdrawals blocked until the above checks pass.

## Current safety state

No PR was merged. No Railway deployment was made. No production variables, genesis, balances, reserve UTXOs, trading, or withdrawal controls were changed.
