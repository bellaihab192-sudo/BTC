# V31 Geth engine source port

This directory ports the reviewed V31 EVM execution, transaction decoding, block transition, commitment, snapshot, and paired-generation journal sources from `tools/evm-execution-prototype` into the exact Go module built by `node/Dockerfile`.

Source branch: `work/v31-canonical-evm-coordinator-ci`.
Source package: `tools/evm-execution-prototype`.
The port preserves the original package implementation and tests. The Go module pins go-ethereum v1.14.13 and uint256 v1.3.1.

## Safety boundary

This is a source relocation, not EVM activation. The node's `cmd/node/main.go`, BTC `AddBlock`, store recovery, P2P fork choice, and Ethereum JSON-RPC are not wired to this package by this commit. The existing fail-closed BTC consensus guard remains authoritative. Do not enable EVM-bearing blocks, expose an active Ethereum RPC, or deploy this as an EVM mainnet until those production call sites are integrated and tested against the same paired canonical generation.
