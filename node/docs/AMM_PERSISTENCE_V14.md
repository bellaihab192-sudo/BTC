# BTC V14 — AMM snapshot persistence

## Scope

V14 addresses the V13 in-memory-state loss on process restart. The AMM package
supports deterministic local snapshots and validation on load.

## Snapshot guarantees

- Versioned JSON envelope.
- Pools serialized in lexical pool-ID order.
- SHA-256 checksum over the version and canonical pool list.
- Atomic temporary-file write and rename; file mode `0600` and data directory
  mode `0700` where created by the node.
- Rejects unsupported versions, duplicate pool IDs, invalid reserves/fees,
  missing owners, non-positive LP balances, overflow, and LP-balance totals
  inconsistent with total shares.
- `Pools()` returns sorted defensive copies for read-only presentation.

## API

`GET /api/v1/amm/state` returns the local snapshot, current chain height and tip,
and explicit flags:

- `consensus_integrated: false`
- `execution_available: false`

The endpoint is read-only. The node loads `data/amm-state.json` on startup; a
missing file produces an empty in-memory development engine. Engine mutations
are not exposed through RPC in this milestone.

## Critical limitations

The snapshot is not part of block headers, transaction IDs, UTXO commitments,
peer synchronization, or chain reorganization. A local checksum detects
accidental/tampered file changes relative to its own stored hash, but does not
prove that reserves exist on-chain. It is not an oracle or a consensus trust
anchor. Do not publish the pools as live markets and do not accept real funds.

## Next consensus work

Define signed AMM transaction actions; deterministic pool identifiers; asset
and reserve conservation; LP share mint/burn rules; fee routing; block-level
state transition validation; canonical-chain replay; reorg rollback/replay;
P2P validation; and adversarial tests before any swap execution endpoint is
considered.
