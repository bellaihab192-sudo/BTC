# BTC Mainnet embedded EVM — consensus profile decision v1

Status: **selected design; not an activation artifact**. This decision records deterministic profile choices authorized by the project owner. It must not be loaded by a node until the activation height is pinned from the canonical BTC mainnet tip and the transition implementation passes release gates.

## Network identity
- Network ID: btc-mainnet-v10
- Chain ID: 5166209612270028405
- EVM block number: containing canonical BTC block height; there is no independent EVM fork-choice or block production.
- Activation rule: activate at H + 1, where H is the canonical BTC mainnet tip read from the production node at coordinated release. Pin the resulting integer in the signed production profile before enabling EVM consensus. Never compute H independently at node startup.
- Genesis EVM state: empty state; state root 0x56e81f171bcc55a6ff8345e692c0f86e5b48e01b996cadc001622fb5e363b421.

## Execution rules selected
| Parameter | Selected value | Consensus meaning |
|---|---:|---|
| EVM gas limit | 30,000,000 per BTC block | Fixed limit for profile v1 |
| Initial EIP-1559 base fee | 1,000,000,000 wei | Initial base fee; later blocks use canonical EIP-1559 adjustment |
| EIP-1559 elasticity | 2 | Target gas is 15,000,000 |
| EIP-1559 base-fee denominator | 8 | Standard EIP-1559 adjustment denominator |
| Coinbase / priority-fee beneficiary | 0x000000000000000000000000000000000000dead | Unspendable sink; no operator-controlled fee key |
| Difficulty | 0 | BTC PoW remains the only consensus work |
| PREVRANDAO | unavailable (Random = nil) | Do not synthesize randomness from BTC headers |
| BLOCKHASH window | 256 BTC blocks | Canonical BTC hashes only; zero outside available window |
| Blob base fee | 0 | Blob transactions and blob-specific fork rules disabled in v1 |
| Transaction envelope | EIP-1559 type-2 only | Matches current bounded decoder; reject legacy, type-1 and blob envelopes |

## Fork schedule
Profile v1 enables pre-Shanghai execution rules through London at the activation height: Homestead, EIP-150, EIP-155, EIP-158, Byzantium, Constantinople, Petersburg, Istanbul, Berlin and London. Shanghai and Cancun are not enabled in v1 because the current adapter does not pin their timestamp-based activation semantics and the decoder does not admit blob transactions. They require a separately reviewed profile version and explicit activation timestamps derived from canonical BTC headers.

All fork entries must be sorted and pinned at the same absolute BTC activation height. Do not inherit Geth defaults or copy the public Ethereum mainnet fork schedule.

## Deterministic BTC-to-EVM mapping
1. For every accepted BTC block at height h >= activation_height, use h as the EVM block number.
2. Use the BTC header timestamp as the EVM block timestamp.
3. Use canonical BTC block hash lookup for BLOCKHASH; never use peer-provided or non-canonical hashes.
4. Validate EVM transaction bytes and Chain ID before execution.
5. Execute ordered type-2 transactions against a disposable copy of parent EVM state.
6. Validate transaction root, receipts root, logs bloom, gas used and state root before committing the containing BTC block.
7. Publish BTC and EVM state only through one crash-safe canonical generation/journal. The existing paired snapshot helper is not sufficient by itself.

## Activation-height pinning
The release operator must read the current canonical BTC mainnet tip from the actual production node, verify its hash and height against an independent peer, then set activation_height = H + 1 in one immutable profile artifact. The artifact must be identical on every node and its SHA-256 fingerprint checked at startup and during P2P validation. If the production tip cannot be read and independently corroborated, activation remains disabled.

## Non-negotiable release gates
- One shared candidate transition for AddBlock, P2P branch validation, replay, restart and reorg.
- Atomic BTC/EVM generation publication with crash-injection coverage at every durable write and pointer update.
- Two independent nodes accept the same valid EVM-bearing BTC block and reject altered payloads and commitments.
- Restart and heavier-branch reorg reproduce identical BTC tip, EVM root, receipts and profile fingerprint.
- Ethereum JSON-RPC reports only committed canonical data, including chain identity, block number, transaction lookup, receipts, balances, eth_call and logs.
- No RPC reports EVM active before the activation block is committed.
- No mainnet deployment or removal of the fail-closed guard until all gates pass.

This document selects profile policy. It does not claim that the node currently implements it, that an activation height has been pinned, or that EVM mainnet is live.