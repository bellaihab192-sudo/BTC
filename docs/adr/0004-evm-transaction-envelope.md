# ADR-0004: EIP-1559 transaction envelope validation foundation

- Status: Implemented and CI-tested as isolated validation code; not consensus-active
- Parent source: `fix/v31-source-build-guard`
- Network Chain ID: intentionally not selected
- Production changes: none

## Delivered in this step

The candidate source now includes `internal/evm/tx`, which:

- accepts only typed EIP-1559 transactions (type byte `0x02`);
- parses canonical RLP and rejects non-canonical lengths, malformed lists, trailing bytes, and oversized payloads;
- validates the supplied expected Chain ID, uint256 fee/value fields, nonce/gas integer bounds, recipient encoding, access-list shape and limits;
- validates signature parity, secp256k1 scalar bounds, and the EIP-2 low-S rule;
- reconstructs the EIP-1559 signing payload and recovers the sender from secp256k1;
- calculates the typed transaction hash and signing hash.

Cryptographic dependencies are pinned exactly:
- `github.com/decred/dcrd/dcrec/secp256k1/v4 v4.3.0`
- `golang.org/x/crypto v0.31.0`

## Verification

- Full `go test ./...` passed, including `internal/evm/tx`, in GitHub Actions run `49461330838`.
- Node binary compilation passed in the same run.
- The source guard passed against the pinned tree in run `49461405799`.
- The production-shaped Docker image built successfully without deployment in run `49461405790`.
- Tests cover sender recovery, wrong Chain ID, access-list decoding, high-S rejection, unsupported legacy transactions, malformed/oversized envelopes, canonical RLP rejection, and the known Keccak-256 empty-input vector. A Go fuzz target seeds malformed typed envelopes and asserts the decoder never panics.
- The signature fixture is generated in tests using the pinned secp256k1 implementation; independent external Ethereum transaction vectors remain a required next gate.

## Consensus boundary

This package is intentionally isolated. It does not:
- choose or assume a production EVM Chain ID;
- add EVM transactions to Bitcoin block encoding;
- alter native BTC UTXO transactions, Ed25519 addresses, balances, issuance, or Genesis;
- validate account nonce or balance against persisted EVM state;
- execute bytecode, charge gas, produce receipts, or calculate a canonical EVM state root;
- enable EVM RPC, P2P relay, token creation, swaps, deposits, or withdrawals.

The expected Chain ID is an explicit argument. Unit tests use `1337` only as a local fixture; it is not a network configuration.

## Required next implementation gates

1. Add independent Ethereum transaction vectors and cross-implementation differential tests.
2. Add independent Ethereum execution test vectors for sender recovery, invalid RLP, wrong Chain ID, low-S, and access lists.
3. Implement bounded transaction-pool admission with sender nonce queues and fee validation against explicit block context.
4. Select and pin the exact EVM interpreter/fork only after Go compatibility, license, dependency and deterministic execution review.
5. Implement isolated state snapshots and execution receipts.
6. Integrate ordered EVM execution and state/receipt roots into a versioned block format only after the network identity, activation height and Chain ID are approved.
7. Add two-node and restart/reorg conformance tests before any activation.

No environment flag may activate EVM consensus. Activation requires a future protocol version and coordinated hard-fork plan.
