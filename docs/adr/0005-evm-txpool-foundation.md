# ADR-0005: Isolated EVM transaction-pool foundation

- Status: Implemented and CI-tested as an isolated in-memory foundation; not consensus-active
- Parent: EIP-1559 envelope validation in ADR-0004
- Production changes: none

## Implemented

The new `internal/evm/txpool` package accepts already-decoded EIP-1559 type-2 transactions and provides:

- explicit Chain ID, base-fee, block gas-limit, pool-capacity, per-sender queue, nonce-gap, replacement-bump, minimum-tip, and intrinsic-gas policy supplied by the caller;
- canonical signature/Chain ID validation through `internal/evm/tx`;
- stale nonce and excessive nonce-gap rejection;
- maximum-cost affordability checks using value plus gas limit multiplied by max fee;
- bounded total and per-sender pending queues;
- same-sender/same-nonce replacement only when both max fee and priority fee satisfy the configured bump;
- deterministic block candidate ordering by effective tip, sender bytes, nonce, and transaction hash;
- atomic in-memory pool rebuild against a new canonical account reader and next-block fee/gas context after a reorganization; replay order is deterministic and stale, underfunded, invalid, or underpriced transactions are reported and dropped;
- contiguous nonce selection per sender and block gas-limit enforcement;
- removal of included transactions and a block-context update for base fee and gas ceiling.

The intrinsic-gas function is injected as an explicit deterministic policy. This avoids silently selecting a fork-specific gas schedule before the EVM fork is approved.

## Verification

- Full `go test ./...` passed, including `internal/evm/txpool`, in run `49461711737`.
- Node binary compilation passed in the same run.
- Source baseline guard passed against the pinned source tree in run `49461819146`.
- Production-shaped Docker image built successfully without deployment in run `49461819176`.
- Source tree SHA-256: `152eacb07ca4c0f8890f4faf7e8db915b07a721d907cbc36a9e1181e86af29db`.
- Transaction decoding is checked against an independently published signed Sepolia EIP-1559 example (raw envelope, recovered sender, and transaction hash) from *Mastering Ethereum*, 2nd edition; the vector is pinned to test-only Chain ID 11155111 and does not set a production Chain ID. Reference: https://mastering-ethereum.doge.tg/chapters/transactions.html.
- Reorg revalidation now rebuilds the in-memory pool against replacement canonical account state, dropping stale nonces and transactions that no longer meet balance/fee rules; this remains an explicit caller-controlled operation, not an automatic consensus hook.
- Tests cover reorg stale-nonce and reduced-balance eviction, contiguous nonce selection, effective-tip ordering, replacement bump, stale/gapped nonce rejection, underpriced fee, insufficient maximum-cost balance, block/intrinsic gas limits, pool capacity, and block-context updates.

## Durable pending-envelope recovery (implemented as an explicit API)

The txpool now has a versioned, bounded disk snapshot for signed raw EIP-1559 envelopes:

- `Pool.SavePending(path)` writes a deterministic snapshot with restrictive file permissions, a temporary file, file fsync, atomic rename, and directory fsync.
- `Pool.RestorePending(path, state, baseFee, blockGasLimit)` loads the snapshot and rebuilds a candidate pool against the supplied canonical account reader and next-block context. The existing pool is swapped only after the candidate rebuild completes.
- `LoadPendingFile` rejects truncated JSON, trailing content, unknown fields, unsupported versions, oversized snapshots, invalid envelopes, and Chain ID mismatches. A missing snapshot is treated as an empty pool.
- Restore is explicit. Startup must first load and verify canonical chain/account state, select the reviewed Chain ID and next-block context, pause block production/admission during a canonical-state transition, and only then invoke restoration. The snapshot is never an authoritative account-state source.

Tests cover restart round-trip, restrictive permissions, stale nonce eviction after restart, canonical-balance revalidation, truncated/unknown-field rejection, wrong-Chain-ID rejection, and snapshot limits.

## Non-goals and boundaries

This package is not connected to native BTC mempool, P2P, block validation, or RPC. It remains an isolated pending-transaction queue. Persistence stores signed envelopes only; it does not persist EVM account state, execute bytecode, update account balances/nonces, charge gas, produce receipts, commit state roots, or automatically hook into startup, consensus, or P2P reorg events. The caller must supply a canonical EVM account snapshot and an approved gas policy.

No production Chain ID is selected. Tests use Chain ID 1337 only as a fixture. EVM transactions cannot affect native BTC UTXOs, supply, Genesis, reserve, mining, DEX, bridge, or withdrawals.

## Required next gates

1. Add differential tests against independent Ethereum clients and official transaction vectors.
2. Add differential tests against independent Ethereum clients and official transaction vectors.
3. Wire the explicit pending snapshot API into the reviewed node startup/shutdown lifecycle only after the canonical EVM account reader and network identity are finalized.
4. Define deterministic base-fee evolution and block transaction ordering as consensus rules.
5. Implement the pinned interpreter, state snapshots, receipts, and canonical roots.
6. Integrate EVM execution into a versioned block only after the network Chain ID, activation height, and execution fork are formally approved.
