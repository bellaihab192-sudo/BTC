# Canonical Bitcoin + EVM transition: implementation contract

Status: ENGINEERING SPECIFICATION — NOT IMPLEMENTED, NOT ACTIVATED.

This document defines the minimum safe integration contract for the V10 Bitcoin node.
It does not change genesis or authorize deployment.

## 1. Consensus transition

The canonical block acceptance path must operate on an isolated candidate:

1. Validate the Bitcoin block header, proof of work, timestamp, parent, native transactions,
   UTXO spends/outputs, issuance, fees, and all existing Bitcoin/AMM rules.
2. Load the EVM parent state by the root committed by the canonical parent block. A missing
   parent root, missing trie node, unsupported profile version, or profile fingerprint
   mismatch is a hard rejection.
3. Decode the EVM payload with strict byte, transaction-count, and per-transaction limits.
   Preserve payload order. Recover senders and validate signatures/chain ID using the
   immutable production profile.
4. Build the EVM block context only from fields deterministically derived from the Bitcoin
   block and the validated profile. No wall-clock, RPC, local configuration, or mutable
   external oracle data may enter consensus execution.
5. Execute all EVM transactions sequentially against a copy-on-write candidate state.
   Validate transaction, receipt, state, logs-bloom, gas-used, and fee outputs against the
   block commitment.
6. Publish neither Bitcoin nor EVM candidate state until every native and EVM validation
   succeeds. On any error, canonical height, UTXOs, AMM state, EVM root, and published tip
   must remain byte-for-byte unchanged.

A header commitment is not proof of execution. The existing fail-closed AddBlock guard must
remain until this entire transition is wired and covered by tests.

## 2. Durable publication and crash recovery

The existing EVM trie commit helper explicitly does not provide a cross-database transaction.
Do not call it and then independently mutate the Bitcoin store.

Use one recoverable canonical-generation protocol (or an equivalently proven journal):

- Write immutable Bitcoin and EVM candidate state generations.
- fsync every payload and manifest, then fsync containing directories.
- Manifest binds parent tip, new Bitcoin tip, Bitcoin snapshot digest, EVM state root,
  EVM trie generation/descriptor digest, profile fingerprint, and schema versions.
- Validate the parent still equals the currently published canonical tip.
- Atomically replace one small CURRENT/generation pointer only after both payloads are durable.
- On startup, follow only CURRENT; verify manifest, digests, profile fingerprint, Bitcoin tip,
  and EVM trie root before exposing the node as ready.
- Treat incomplete/orphan generations as noncanonical. Recovery must never choose a branch
  merely because its files exist.
- Reorg handling must replay the candidate branch from a common ancestor and publish a new
  complete generation only after full Bitcoin + EVM validation and cumulative-work selection.

The existing snapshot bundle is a useful primitive, but it is not currently wired into
AddBlock, P2P selection, store.Load, startup readiness, or reorg selection. Its current
manifest must be extended to bind the EVM root and profile fingerprint before production use.

## 3. One validation path

AddBlock, peer-chain validation, store recovery, restart verification, and reorg replay must
call the same deterministic block-transition function. They must not have separate EVM
validation implementations.

P2P may relay unvalidated payload bytes, but must never advertise a branch as accepted or
canonical until full deterministic replay succeeds. Store.Load must fail closed on any
missing or corrupt EVM generation; it must not silently reset EVM state to an empty trie.

## 4. Required regression tests

- Legacy genesis hash and legacy blocks remain byte-for-byte compatible when EVM is absent.
- Valid EVM payload executes deterministically on two independent nodes.
- Invalid signature, wrong chain ID, malformed payload, unsupported fork, missing parent root,
  and every commitment mismatch reject without any canonical mutation.
- Failure injection at each persistence/fsync/rename boundary leaves either the old complete
  generation or the new complete generation visible, never a mixed generation.
- Restart verifies the same Bitcoin tip and EVM root.
- Reorg to a higher-work branch restores both Bitcoin and EVM state; losing branches do not
  leak state or receipts.
- P2P sync and store recovery produce byte-identical canonical state.
- Resource limits prevent oversized payloads, transaction floods, and unbounded trie work.

## 5. Production profile gate

The owner-approved production EVM Chain ID is the exact decimal value
`5166209612270028405`. It is pinned by the strict profile validator in PR #42.
Approval of this identifier does not by itself activate EVM, publish an RPC endpoint,
or prove that a profile is loaded by the running node.

The remaining profile parameters must be explicitly frozen and fingerprinted before
activation: activation height, genesis EVM state root, supported fork schedule, gas limit,
base-fee policy, blob policy, coinbase/beneficiary, difficulty mapping, and Bitcoin
BLOCKHASH window semantics. No defaults may be invented for consensus-critical values.
The node must report the exact approved `eth_chainId` only when the profile is admitted,
and must continue to report execution/consensus as disabled until the canonical transition
is implemented and verified.

## 6. Release gates

Do not remove the fail-closed guard, merge activation code, publish a production RPC endpoint,
or enable token deployment, trading, deposits, or withdrawals until all tests above pass on
the exact materialized production source and two independently operated nodes, and the
production profile has been approved, fingerprinted, and loaded.
