# V31 materialized source inspection

The integration workflow exports the exact node source archive after extraction as the `v31-materialized-node-source` artifact. Review the extracted `AddBlock`, persistence, recovery, and reorganization paths before changing consensus behavior. The EVM fail-closed guard remains enabled until deterministic execution is wired into every canonical validation and replay path.
