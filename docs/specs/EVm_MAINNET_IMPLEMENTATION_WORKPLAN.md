# Embedded EVM Mainnet Implementation Work Plan

Status: REVIEW PLAN ONLY — NO PRODUCTION CHANGES AUTHORIZED

This plan turns `BTC_MAINNET_EMBEDDED_EVM_CONSENSUS_DRAFT_V1.md` into an implementation sequence. Work must be performed against the exact source tree used by the production Docker build, not an isolated prototype directory.

## Phase A — Establish the actual build and consensus boundary

- Trace Dockerfile/archive/overlay steps to the exact Go source tree and record its commit and SHA-256 manifest.
- Identify the one canonical block acceptance function, currently expected to be `Chain.AddBlock`, and every caller: local mining, P2P chain acceptance, replay, startup recovery, snapshot import, and reorg.
- Record current serialization and block-hash behavior with golden vectors for Genesis and historical blocks.
- Identify current durable BTC store format, write ordering, fsync behavior, locking, and canonical-tip publication.
- Exit criterion: reproducible build from the exact materialized source and a call graph proving every canonical path reaches the same block transition.

## Phase B — Specify and implement the unified state transition

- Define an immutable parent-state input and staged next BTC/EVM states.
- Validate BTC header, PoW, ancestry, native transactions, coinbase, UTXO and existing AMM rules without publishing partial state.
- Decode the canonical EVM payload and validate the pinned profile, envelope bounds, signatures, Chain ID, nonce, fees, and gas.
- Execute transactions in block order using the pinned Geth transition implementation.
- Recompute all EVM commitments from execution; never trust peer-provided roots.
- Stage both state domains and the block index under a single crash-safe generation protocol.
- Publish exactly one canonical pointer only after both state generations and their manifest are durable.
- Exit criterion: failure injection at every write/publication boundary proves recovery chooses either the complete old generation or complete new generation, never a mixed state.

## Phase C — Route all node paths through the same transition

- P2P full-block acceptance and heavier-chain selection call the unified validator.
- Startup and replay reconstruct BTC and EVM state together from canonical blocks.
- Reorg disconnects both domains to the common ancestor, then replays the candidate branch through the same transition.
- Snapshot import verifies the BTC and EVM roots and manifest against replay or a separately trusted verification process.
- Mempool revalidation runs after canonical changes; mempool contents never become consensus state.
- Exit criterion: tests demonstrate there is no alternate BTC-only acceptance or persistence route for activated blocks.

## Phase D — Two-node and differential conformance

Run two independently configured node processes with separate data directories and databases. Compare after each block:
- canonical block hash and height;
- BTC UTXO commitment / spendable outputs;
- EVM state root, transaction root, receipts root and logs bloom;
- receipts, logs, gas used, balances, nonces and contract storage.

Then restart both nodes, replay from durable storage, disconnect/reconnect peers, synchronize from genesis and a verified snapshot, and perform a reorg containing both EVM value transfers and contract storage changes. Compare execution against an independent client pinned to the exact same EVM fork rules.

## Phase E — Production profile and activation ceremony

- Complete every null field in `evm-mainnet-profile.template.json` using reviewed, reproducible values.
- Verify Chain ID registry acceptance and that production RPC endpoints actually exist.
- Generate a canonical profile digest; every validator must report the same digest.
- Review activation height and hard-fork coordination, operator runbook, backup/restore, rollback and incident response.
- Obtain explicit operator approval separate from code review.
- Only after all prior phases pass may a separate change request propose merge, deployment, and activation.

## Mandatory stop conditions

Stop and keep EVM fail-closed if:
- the build source cannot be reproduced;
- any consensus-critical profile field is missing or differs between nodes;
- any canonical path bypasses unified BTC/EVM validation;
- any root, receipt, log, or gas result differs between independent nodes;
- crash recovery can publish mixed state;
- replay, restart, P2P sync, or reorg fails;
- pre-activation BTC hashes, balances, or consensus behavior change unexpectedly.

No phase in this document authorizes Genesis changes, NetworkID changes, balance migration, bridge minting, AMM activation, staking, exchange trading, deposits, withdrawals, or Railway production deployment.
