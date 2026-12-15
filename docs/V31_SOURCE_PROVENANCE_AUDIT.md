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
3. The artifact was downloaded and independently inspected in a clean temporary directory. SHA-256 of the downloaded **review artifact ZIP** (not the original repository source archive) is:
   `c9591c7fb22d867bcaa449ed89482dca8cfcf294a4b7d24235d263978e6bb78b`
   The extracted 65-file tree has a deterministic path/content tree digest of:
   `bc0a90b5cb18d1a56f830c790d7a9c9f619958cc83731c2d122510c3a48496f6`
   Tree digest procedure: sort all regular files by relative POSIX path; for each file append `relative_path + NUL + lowercase_hex(SHA256(file_bytes)) + LF` to the digest stream; SHA-256 the resulting stream.
4. The extracted tree was independently re-tested:
   - `go test ./...` passed for cmd/node and all packages.
   - `go build -trimpath -ldflags='-s -w' -o /tmp/btc-node-review ./cmd/node` passed.
   - These checks validate the downloaded review artifact contents, not the deployed Railway binary.
5. The extracted source and manifest report:
   - Go module: `bitcoin-core-v3`, Go 1.22.
   - `NetworkID = "btc-mainnet-v10"`.
   - `InitialReward = 3_809_532_887` base units.
   - Genesis hash in candidate manifest: `bfb41a155050972de714a51ed3a8a2ebbad169b374692da894b2238aefc3fe31`.
   - Candidate manifest says the 5,000,000 BTC reserve is committed to candidate consensus but not deployed.
   - Node status string: `mainnet_genesis_v10_candidate_not_launched`.
6. The mining endpoints are present, but `POST /api/v1/mining/start` returns HTTP 503 until the canonical Genesis contains the exact 5,000,000 BTC reserve output with the expected asset, address, and tags. Thus the presence of the API is not evidence that mining is enabled.
7. The checked-in root `types.go` on the same baseline reports `NetworkID = "btc-mainnet-candidate-v8"` and `InitialReward = 50 * Unit`. These are not safe to reconcile by guessing; the actual chain's genesis hash and historical state must determine the canonical parameters.
8. The source-baseline guard in PR #17 fails while the Dockerfile and build/inspection workflows still refer to the legacy archive. This is an intentional release blocker, not a Go test failure.

## Required next steps

1. Import the exact reviewed source tree into a dedicated, reviewable branch without regenerating or editing consensus files.
2. Record the review-artifact hash above as evidence, then calculate a separate SHA-256 for the imported source tree using a deterministic tree-hash procedure and record the source commit/tree provenance. Do not label the artifact ZIP hash as the original source archive hash.
3. Compare the imported tree against the original archive, Dockerfile patch scripts, V31 P2P additions, and network manifest.
4. Reconcile NetworkID, genesis hash, reward schedule, and reserve allocation only against the canonical genesis and chain data; add regression tests that assert those exact values.
5. Change the build to compile the pinned imported source directly, then run full tests and two-node synchronization/restart/reorg conformance.
6. Keep merge, Railway deployment, mining activation, trading, and withdrawals blocked until the above checks pass.

## Current safety state

No PR was merged. No Railway deployment was made. No production variables, genesis, balances, reserve UTXOs, trading, or withdrawal controls were changed.
