# V31 Build Baseline Audit — EVM Work

- Audit status: source composition partially verified; release baseline not yet reproducible.
- Audit branch: `feature/v31-evm-compatibility-architecture`
- Production impact: none. This document does not change consensus, balances, transactions, RPC settings, or Railway deployments.

## Evidence collected from `v31-two-node-integration-gate`

The Dockerfile uses the following build sequence:

1. Starts from `golang:1.22-alpine`.
2. Unpacks `bitcoin_btc_v29_final_launch_gate.zip` into a temporary directory and locates the first `go.mod`.
3. Copies observer-sync sources into the extracted tree.
4. Runs the GROSS CHAIN observer patch, adds the website files, then runs the official-site and canonical-AMM-quote patches.
5. Copies the Bitcoin Mainnet RPC client and runs its patch.
6. Deletes every existing Go file under the extracted `internal/p2p` directory, then replaces that directory's Go sources with the three `p2p-v31` files.
7. Runs `go test ./...` and builds `./cmd/node`.

This confirms the production build is a composed artifact, not simply the checked-in Go tree at the branch root. The archive filename contains `v29`, but the filename alone does not establish the archive's actual source version.

## Pinned Git blob identifiers

These are Git blob object IDs returned by GitHub, **not SHA-256 file digests**.

| Build input | Git blob ID |
|---|---|
| `Dockerfile` | `29f60ab1684cc842011b2c7040c12863d9e8de88` |
| `go.mod` | `19bb73abf00be50580d2f60e152fd7b12951a767` |
| `p2p-v31/p2p.go` | `3bd51c3147c90cbde2cdb1dfc962c607fe45d0dc` |
| `.github/scripts/patch_official_site.py` | `c97d3250465c09e900740613a31d39f6e0f78b44` |
| `.github/scripts/patch_canonical_amm_quote.py` | `c21fd75adf60c8e840245ec9be41ce60f9e4e603` |
| `.github/scripts/patch_bitcoin_mainnet_rpc.py` | `bb3fec54770b4df80295e8f0355dbb325130179a` |
| `.github/scripts/patch_gross_chain_observer.py` | `01152de8f7631fa3c7299004cefc340f04d65282` |
| `bitcoin_btc_v29_final_launch_gate.zip` | `cf0003557a7a808a8f97fcce666591316a97ea51` |

## Findings relevant to the EVM implementation

- The checked-in `go.mod` declares only the module and Go version; it has no EVM execution dependency.
- The P2P file supplied to the build is a separate implementation copied over the archive's `internal/p2p` directory.
- Its transaction relay requires an `OnTransaction` callback; if no validator is configured, it explicitly rejects relayed transactions.
- The in-repository two-node integration test runs two node instances in one test process. It is useful as a TCP integration test, but it is not evidence of two independently deployed production nodes.
- The Mainnet RPC patch accepts already-signed Bitcoin raw transactions and checks that the provider reports `chain=main` and `initialblockdownload=false`. This is separate from native UTXO transaction signing on this chain.
- The canonical AMM quote patch labels quotes as indicative and explicitly reports `execution_available: false`; it does not activate swaps.

## Remaining blockers before EVM implementation can be safely merged

1. The ZIP central directory and stored `go.mod` have now been inspected. Remaining: decompress and compare the archive's Go source against the expected V31 source, then identify its exact source commit/version. The archive Git blob ID is pinned above.
2. Produce a reproducible source manifest containing the archive's SHA-256, all patch SHA-256 values, Go toolchain version, and final source tree identity.
3. Build the exact composed source and run its complete test suite; preserve the build logs and binary digest.
4. Run two separately launched node processes against independent persistent data directories and verify block/state agreement, transaction validation, restart recovery, and reorganization behavior.
5. Only after those gates, select and pin the EVM implementation/library and define the consensus activation, EVM chain ID, state/receipt commitments, gas rules, persistence, reorg handling, P2P/mempool validation, and JSON-RPC surface.

## Safety boundary

Do not accept `0x...` destinations in the native UTXO send path. Do not alter the native `btc...` address rules. Do not mint or credit EVM BTC balances, deploy an ERC-20 representation, change the network genesis/consensus identity, enable swaps, or enable deposits/withdrawals until the corresponding consensus and backing proofs are independently verified.


## Additional archive inspection (2026-12-15)

The ZIP central directory was parsed from the exact base64 content returned by GitHub. Observed facts:

- Total archive size: 123,519 bytes.
- ZIP entries: 81 (including directory entries).
- The archive's stored `go.mod` was extracted without decompression and reads:
  ```
  module bitcoin-core-v3

  go 1.22
  ```
- The archive includes `network/mainnet-candidate.json`, not a plainly named final-mainnet network configuration.
- The archive includes `internal/core/types.go`, `cmd/node/main.go`, `internal/amm/engine.go`, `internal/core/amm_reserve_consensus_test.go`, and AMM documentation with version labels V12 through V28.
- The repository branch does not expose these archive paths as individual tracked files; they exist inside the ZIP artifact. The archive therefore needs extraction in a build-capable environment before source-level comparison is complete.

This narrows the issue: the base artifact is demonstrably a candidate-era packaged source tree with legacy AMM version artifacts. It is not sufficient evidence of the final V31 consensus source. No claim is made that the binary is necessarily V29; the exact source lineage remains unresolved until the ZIP is extracted and compared.
