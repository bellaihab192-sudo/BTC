# BTC Mainnet Embedded EVM — Actual Build Source Audit v1

**Status:** source audit only; no node code, consensus rules, Genesis, NetworkID, balances, or deployment settings changed.  
**Audited ref:** `feature/v10-evm-block-transaction-payload`  
**Audit date:** 2026-12-15

## 1. Executive finding

The Docker build source is `node-source/final-mainnet-candidate-v10/`, not the similarly named `node-source/reviewed-mainnet-candidate-v10/` tree and not the temporary source assembled by the materialization workflow.

Root `Dockerfile` copies `node-source/final-mainnet-candidate-v10/` into the Go build context. Its build stage runs `go test ./...` and builds `./cmd/node`. The pinned-image workflow independently hashes this same `final-mainnet-candidate-v10` directory before building the root Dockerfile.

The final source's `SOURCE_PROVENANCE.txt` identifies its overlays as:
`bridge-observer-sync,official-site,canonical-amm-quote,bitcoin-mainnet-rpc,p2p-v31,process-restart-reorg-integration-test,evm-type2-transaction-decoder-signer-recovery,evm-bounded-txpool-foundation`.

By contrast, `.github/workflows/materialize-final-node-source.yml` assembles a temporary tree under `/tmp/btc-final-build-source` from `reviewed-mainnet-candidate-v10`, applies additional EVM commitment/runtime/fail-closed/recovery overlays, tests and builds that temporary tree, then uploads it as a CI artifact. It does **not** copy that generated tree into `node-source/final-mainnet-candidate-v10/`. Therefore those materialization-only changes are not automatically part of the root Docker build source.

## 2. Actual build chain

```text
root Dockerfile
  └─ COPY node-source/final-mainnet-candidate-v10/ ./
       └─ go test ./...
       └─ go build ./cmd/node
            └─ cmd/node/main.go
                 ├─ store.Load(chain.json)
                 ├─ p2p.New / Listen / optional Sync
                 ├─ core.Chain.AddBlock via mining and P2P candidate replay
                 └─ store.Save(chain.json)
```

The root Dockerfile and `node-source/final-mainnet-candidate-v10/Dockerfile` are separate build descriptions. The root Dockerfile is the one that controls the repository-root Docker build used by the pinned-image workflow.

## 3. Canonical BTC transition

File: `node-source/final-mainnet-candidate-v10/internal/core/types.go`

- `Block` currently serializes NetworkID, Height, Timestamp, PrevHash, Nonce, Transactions and Hash. It has no EVM transaction payload or EVM commitment fields.
- `Chain.AddBlock` is the canonical BTC block-validation and state-transition entry point (starts at line 1011 in the audited revision).
- It checks NetworkID, height/parent, median-past timestamp, block hash, PoW, coinbase and BTC reward.
- It clones the BTC UTXO and AMM fee maps, validates ordinary transactions, liquidity actions and AMM transitions, then publishes UTXOs, issuance, AMM ledgers and the block.
- There is no EVM transaction execution, EVM state-root comparison, receipts-root comparison, gas accounting or atomic BTC+EVM state publication in this actual build source.

## 4. P2P, fork choice and reorganization

File: `node-source/final-mainnet-candidate-v10/internal/p2p/p2p.go`

- `acceptChain` rebuilds a peer candidate from Genesis by calling `candidate.AddBlock` for each remote block.
- It compares cumulative work, identifies the common ancestor, and calls `OnReorg` with orphaned and attached BTC transactions.
- On adoption, it copies only `Blocks`, `UTXOs` and `Issued` from the candidate into the existing chain object (around lines 155–158). It does not copy the AMM pool registry, AMM fee accrued/claim/remainder maps, and there is no EVM state to publish.
- Consequently the P2P reorg publication is not a complete copy of the current BTC consensus state even before EVM integration. This must be corrected and tested as part of a unified canonical-state publication, not patched as an EVM-only sidecar.
- P2P currently exchanges whole-chain snapshots and relays pending BTC transactions to known peers; this is not a block-by-block EVM execution protocol.

## 5. Persistence and replay

Files:
- `node-source/final-mainnet-candidate-v10/internal/store/store.go`
- `node-source/final-mainnet-candidate-v10/internal/core/replay.go`
- `node-source/final-mainnet-candidate-v10/cmd/node/main.go`

- `store.Save` JSON-serializes the BTC `core.Chain` and atomically renames a temporary file.
- `store.Load` reads the saved BTC blocks, starts from `core.NewGenesis`, and replays every block through `AddBlock`; persisted UTXOs are not trusted.
- `ReplayCanonical` likewise rebuilds only the BTC `core.Chain` by replaying blocks through `AddBlock`.
- `main.go` loads `chain.json`, creates a P2P node, and supplies a save callback. The node's chain persistence therefore has no paired EVM trie/state database in this actual build tree.
- The process restart/reorg integration test exercises BTC chain sync, adoption, persistence and reload. It does not prove EVM state recovery because this build source has no EVM execution state.

## 6. What the current EVM package actually provides

The actual build tree contains:
- `internal/evm/tx/decode.go`: bounded EIP-1559 type-2 decoding and sender recovery. Its package comment explicitly says it is not wired into block consensus or a transaction pool.
- `internal/evm/txpool/pool.go`: bounded pending-pool admission against an abstract `AccountReader`. Its package comment explicitly says it is isolated from the native UTXO mempool and is not wired into block consensus.

The audited `internal/evm` tree does not contain the geth-backed execution runtime, canonical EVM state database, block executor, receipts/state-root commitment verifier or paired BTC/EVM state publisher described by the materialization workflow. The txpool's account-reader interface is not a canonical account state implementation.

## 7. Required implementation order (do not bypass)

1. **Source-of-truth decision:** make the exact tested EVM-enabled source tree the same directory copied by the root Dockerfile, or change the root Docker build to consume a reproducibly generated and pinned artifact. There must be one auditable source of truth.
2. **Canonical state model:** define a single immutable candidate transition containing BTC UTXO/issuance/AMM state and EVM state/receipts/commitments. No partial publication.
3. **Block consensus:** integrate deterministic EVM execution and commitment validation directly into the actual `Chain.AddBlock` path; keep unconfigured or invalid EVM commitments fail-closed.
4. **P2P and reorg:** make candidate reconstruction execute the exact same transition; atomically publish every BTC and EVM consensus map/root after work selection; reconcile both transaction pools.
5. **Persistence and recovery:** persist/recover the canonical EVM state and its block association; verify state roots by replay from the same Genesis; define crash-safe publication and reorg rollback semantics.
6. **Conformance:** run independent two-node tests for valid/invalid EVM transactions, divergent ordering, block replay, process restart, competing-chain adoption, rollback, and deterministic roots. Add differential execution tests against the pinned Geth revision.
7. **Activation ceremony:** only after reviewed profile values, chain-ID/fork schedule, activation coordination and external audit are approved. Do not invent the missing values.

## 8. Safety status

This audit did not modify node code or production. No EVM mainnet activation, public RPC enablement, exchange listing, bridge, staking, trading, deposits or withdrawals are authorized by this document. Existing Genesis and NetworkID must remain unchanged.
