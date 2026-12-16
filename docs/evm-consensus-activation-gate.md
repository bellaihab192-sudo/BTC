# V31 EVM consensus activation gate

Status: BLOCKED — specification and admission gate only. This file does not activate EVM.

## Immutable production inputs

The only previously owner-approved value recorded by this repository is the EVM Chain ID:
`5166209612270028405`. It is not sufficient to construct a production profile.

The following inputs MUST be supplied by an explicit owner-approved, reviewed source before a production profile can be admitted:

- network identifier and profile schema version;
- EVM activation height;
- genesis EVM state root and the genesis allocation/state artifact from which it is reproducibly derived;
- complete hard-fork names, ordering, activation heights, and fork-specific parameters;
- gas-limit policy;
- beneficiary/coinbase policy;
- difficulty mapping from the BTC PoW block;
- base-fee and blob-fee policies, including activation semantics;
- BLOCKHASH lookup window and the exact BTC-to-EVM block-hash mapping;
- timestamp and any randomness/PREVRANDAO semantics.

No example height, root, fork schedule, fee value, or default may be copied into production configuration. Missing, duplicate, ambiguous, unsupported, or inconsistent values must keep EVM disabled.

## Profile admission

1. Decode a bounded profile with unknown-field rejection and no trailing data.
2. Validate every required field and all cross-field constraints.
3. Canonically serialize it and calculate SHA-256 over the canonical bytes.
4. Persist the exact profile bytes and fingerprint with the EVM database metadata.
5. On every open/restart, verify schema version, network ID, Chain ID, fingerprint, genesis root, and database identity before serving execution or RPC.
6. Treat a missing profile, changed profile, missing trie node, or root mismatch as a startup failure. Never silently create an empty EVM state database.

A fingerprint is an identity check, not proof of owner approval. Approval provenance must be recorded separately and reviewed.

## One canonical BTC/EVM transition

The single deterministic transition function must be called by all of:

- native AddBlock;
- peer-chain candidate validation and chain selection;
- startup/store recovery;
- restart verification;
- reorganization replay.

The function must validate native BTC consensus first, load the EVM parent root committed by the canonical parent, execute ordered EVM transactions under the admitted profile, and verify transaction/receipt/gas/bloom/state-root commitments. It returns an isolated candidate pair and must not mutate canonical state.

## Durable atomic publication

- Persist immutable BTC and EVM candidate generations.
- Ensure EVM trie nodes are durable before publishing their descriptor.
- Bind the journal record to parent tip, new tip, fork point, BTC snapshot digest, EVM descriptor digest, EVM state root, profile fingerprint, and storage schema versions.
- Verify the parent tip with compare-and-swap.
- Publish canonicality through exactly one durable generation pointer after both payloads and containing directories are synced.
- Recovery follows only that pointer and verifies every digest and root before readiness.
- Reorgs replay both domains from the common ancestor and publish only after full validation and strictly greater cumulative BTC work.
- Orphan generations are never canonical.

The existing prototype `PublishCommittedStateSnapshot` is explicitly not a cross-database transaction. It must not be used as if it were one. The `AtomicJournal` is a persistence primitive; it is not production integration until native AddBlock, store loading, P2P selection, restart, and reorg all use the same transition and publication protocol.

## Required test gates

- Legacy BTC genesis and legacy blocks remain byte-identical when EVM is absent.
- Missing/altered profile and mismatched database fingerprint fail closed.
- EVM payload ordering, signatures, chain ID, fork rules, fees, receipts, gas, bloom, and state root are deterministic on two independent nodes.
- Invalid payloads and every commitment mismatch leave BTC UTXOs, BTC tip, EVM root, receipts, and published generation unchanged.
- Crash injection at every file write, fsync, rename, and pointer publication boundary yields either the old complete pair or the new complete pair, never a mixed pair.
- Restart reproduces the same BTC tip and EVM root.
- Reorg replay restores both states from the common ancestor and rejects non-heavier or unrelated branches.
- P2P synchronization and local recovery produce byte-identical canonical state.
- The exact materialized Docker build source, not merely repository-side prototype files, passes CI.
- Two independently operated nodes pass sync, restart, and reorg tests against the same approved profile.

## Release policy

Until every gate above passes on the exact production source and the profile approval provenance is reviewed:

- keep the fail-closed EVM guard;
- do not advertise EVM as active;
- do not expose production EVM RPC as ready;
- do not enable token deployment, deposits, withdrawals, swaps, or trading on EVM state;
- do not change BTC genesis, issuance, balances, or existing canonical history.

A successful unit test, CI build, journal test, or profile fingerprint alone does not authorize activation.
