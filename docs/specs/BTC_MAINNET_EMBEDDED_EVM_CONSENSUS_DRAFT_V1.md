# BTC Mainnet Embedded EVM Consensus Specification (Draft v1)

- Status: **DRAFT — REVIEW REQUIRED — NOT ACTIVE**
- Target repository: `bellaihab192-sudo/BTC`
- Network identity retained: `btc-mainnet-v10`
- Architecture: one Bitcoin PoW/UTXO chain with a consensus-committed EVM execution domain
- This document is a protocol proposal. It is not a production profile, activation notice, or deployment authorization.

## 1. Goals and invariants

1. EVM transactions execute **inside the same canonical BTC block sequence**. This is not a second chain, sidechain, or independently advancing EVM network.
2. Bitcoin's existing PoW, header ancestry, native UTXO ownership, native transaction signatures, subsidy, and supply rules remain authoritative and unchanged.
3. Native BTC remains a native UTXO asset. An EVM account balance is a separate state domain; EVM activation does not mint ERC-20 BTC or create a bridge claim.
4. Every validating node derives the same BTC state, EVM state, receipts, logs, and commitments from the same parent state and block bytes.
5. No EVM-bearing block is accepted unless the complete EVM transition and every commitment validate.
6. Before activation, legacy block serialization and hashes must remain byte-for-byte unchanged. The current Genesis hash and all historical block hashes are regression fixtures.
7. No production activation, merge, deployment, balance mutation, bridge settlement, trading, or withdrawals are authorized by this draft.

## 2. Network identity and parameters

| Parameter | Draft rule | Approval status |
|---|---|---|
| BTC NetworkID | Preserve `btc-mainnet-v10` exactly | Existing identity; do not alter |
| Bitcoin Genesis | Preserve byte-for-byte | Existing identity; do not alter |
| EVM Chain ID | Must be an explicit positive EIP-155 integer, pinned in the signed production profile | **Unselected** |
| Chain ID candidate | `5166209612270028405` may be reviewed as a candidate only; it is not reserved, registered, or official | **Not approved** |
| EVM activation height | One explicit future BTC block height, identical on all nodes | **Unselected** |
| EVM genesis state root | Computed from a reviewed deterministic allocation/deployment manifest | **Unselected** |
| EVM fork schedule | Exact named execution-spec forks and activation rules, pinned to the selected Geth release/spec revision | **Unselected** |
| Gas limit / elasticity / base-fee parameters | Explicit consensus values; no client defaults | **Unselected** |
| EVM fee recipient | Explicit 20-byte address committed in each activated block, subject to validation rules below | Format specified; policy review required |
| Precompiles | Exact allowlist and fork activation; no host-specific additions | **Unselected** |
| State-trie format | Pinned Geth-compatible trie/state scheme and database version | Must be fixed before activation |

No implementation may silently substitute Chain ID 1, 1337, Sepolia, a random ID, or a locally configured value. A candidate Chain ID must be checked against the public chain registry and accepted there before it is described as registered; registry absence is not a reservation.

## 3. Transaction envelope and bounded payload

- The activated block carries an ordered list of raw, signed EVM transaction envelopes.
- Initial supported transaction type: EIP-1559 type-2 transactions only. Additional types require a separately versioned consensus change.
- Every transaction must recover a sender using secp256k1 rules and carry the exact production Chain ID.
- Validate nonce, intrinsic gas, value and fee fields, sender balance, access list, calldata bounds, signature canonicality, and duplicate transaction identity before execution.
- Transactions execute strictly in the committed block order. No sorting or reordering is permitted during validation.
- Existing agreed safety limits are retained: **at most 256 EVM transactions per block** and **at most 2 MiB total encoded EVM transaction payload per block**. Both limits apply identically to block construction, P2P admission, and consensus validation.
- A transaction exceeding a bound is rejected; nodes must not truncate or partially accept a payload.
- The mempool is non-consensus. A miner's selected ordered block payload is consensus data and must be revalidated from scratch.

## 4. Block commitment and canonical encoding

After activation, the block must carry one versioned EVM commitment object. The final binary encoding must be specified and tested before implementation; conceptual fields are:

- commitment version;
- ordered raw signed transaction envelopes;
- EVM transaction root;
- EVM post-state root;
- EVM receipts root;
- logs bloom;
- gas used and consensus gas limit;
- base fee per gas;
- EVM fee-recipient address;
- any additional fields required by the pinned execution-spec fork.

All fields affecting validity must be included in the canonical block serialization and block hash. The design must avoid circular hashing. The EVM commitment is absent before activation, preserving legacy hashes. After activation, omission, malformed encoding, unsupported commitment version, or mismatched roots makes the block invalid.

The exact hash function, trie encoding, list ordering, integer encoding, optional-field rules, and domain separation must be written as normative wire-format rules with golden test vectors. JSON serialization must not be used as a consensus encoding.

## 5. Deterministic BTC-to-EVM block context

For each activated BTC block, the EVM execution context is derived only from consensus-validated BTC data and the pinned profile:

- block number: the containing BTC block height;
- timestamp: the validated BTC block timestamp, subject to existing BTC timestamp consensus rules;
- difficulty: the validated BTC PoW difficulty converted by a specified deterministic integer rule;
- gas limit and base fee: derived from the parent EVM context using the pinned EVM fork rules and explicit profile parameters;
- coinbase / fee recipient: the committed 20-byte EVM fee-recipient field;
- BLOCKHASH: canonical ancestor BTC block hashes only, with a fixed consensus lookup window and exact behavior outside the window.

No wall clock, RPC result, network request, environment variable, local config, random source, or nondeterministic host input may affect execution. PREVRANDAO semantics must be explicitly selected by the pinned fork rules; PoW difficulty or an arbitrary random value must never be substituted for it. If the chosen execution rules require a value the BTC chain cannot provide, that fork is not eligible until a deterministic rule is specified.

## 6. Execution and fee accounting

- Execute with one pinned Geth implementation version and an independently identified execution-spec revision. Client upgrades that can alter state transition semantics require a consensus upgrade.
- Each block executes against the exact parent EVM state root.
- EIP-1559 base-fee calculation, gas schedule, refund rules, intrinsic gas, precompiles, opcodes, and fork behavior must match the pinned fork specification exactly.
- Enforce both per-transaction gas limits and the block gas limit. Aggregate gas used must equal the recomputed receipt total and not exceed the block limit.
- Proposed fee accounting: base fee is burned within the EVM accounting domain; priority fee is credited to the block's committed EVM fee recipient. This is a protocol choice requiring review before freezing the profile. It does not create or spend native BTC.
- A failed or reverted EVM call consumes gas and produces the exact failure receipt required by the selected fork; it does not invalidate the block solely because execution reverted.
- Invalid signature, wrong Chain ID, invalid nonce, insufficient funds, invalid fee parameters, intrinsic-gas failure, or block-gas overflow invalidates the block.
- The EVM state transition must not read or mutate native UTXOs. Any BTC-to-EVM representation requires a separate bridge specification, escrow controls, proof verification, and mint/burn accounting.

## 7. Unified block transition and atomic publication

The node must expose one canonical transition function conceptually equivalent to:

`ApplyCanonicalBlock(parentBTCState, parentEVMState, block) -> (nextBTCState, nextEVMState, receipts, commitments)`

It must:

1. validate BTC header, PoW, ancestry, native transactions, coinbase, and UTXO transition;
2. validate the EVM commitment envelope and transaction bounds;
3. validate every EVM transaction and execute them in committed order against the parent EVM root;
4. recompute transaction, state, receipt, bloom, and gas commitments;
5. reject the entire block if any BTC or EVM validation fails;
6. publish both state domains and canonical metadata as one recoverable canonical generation.

A BTC state update must never be visible as canonical if the matching EVM state generation is missing, and vice versa. A database transaction spanning separate engines must not be assumed. Use a crash-safe generation protocol: write immutable BTC/EVM state generations and checksummed manifest, fsync required data, then atomically replace one canonical CURRENT pointer. Recovery must either select the previous complete generation or the new complete generation; it must never expose a mixed pair. Define and test cross-process locking and concurrent writer exclusion.

The EVM trie database may cache nodes, but every canonical root must be reopenable and verifiable. The canonical block sequence remains the source of truth.

## 8. All canonical paths use the same transition

The exact same consensus transition and validation rules must be used for:

- local block production and candidate validation;
- P2P block announcement and full-block acceptance;
- peer chain synchronization and heavier-chain selection;
- startup and durable store recovery;
- snapshot import and verification;
- canonical replay from Genesis;
- fork choice and reorganization;
- orphaned receipt/log/index removal and transaction-pool revalidation.

No path may bypass EVM execution by trusting a peer's state root or loading a cached root without replay/verification. A reorganization must roll back both state domains to the common ancestor and replay the new branch in order before publishing the new canonical generation.

## 9. P2P protocol and upgrade coordination

- Advertise an explicit protocol capability/version for EVM commitment support.
- Before activation, legacy peers may continue under the unchanged legacy rules.
- At and after activation, a node that cannot validate the EVM rules must not claim to validate the upgraded chain or serve as a consensus peer.
- Activated peers must reject blocks that omit the EVM commitment or provide invalid EVM roots.
- Define activation-boundary behavior, peer negotiation, minimum supported protocol version, and operator upgrade instructions before activation.
- No unilateral activation based only on a local environment variable or UI setting is allowed.

## 10. RPC and wallet behavior

Production EVM JSON-RPC may be enabled only after it reads from the canonical persisted EVM state and the node passes all activation gates. Required methods include:

- `eth_chainId`, `eth_blockNumber`, `eth_getBalance`, `eth_getTransactionCount`;
- `eth_call`, `eth_estimateGas`, `eth_gasPrice`, `eth_feeHistory`;
- `eth_sendRawTransaction`, `eth_getTransactionByHash`, `eth_getTransactionReceipt`;
- `eth_getBlockByNumber`, `eth_getBlockByHash`, `eth_getLogs`.

RPC must report the actual pinned Chain ID and canonical block/state data. It must not report pending transactions as confirmed. Wallets must display native `btc...` UTXO addresses and EVM `0x...` accounts as separate address types and prevent cross-domain address confusion. Native BTC balances must never be inferred from EVM account balances.

## 11. Conformance, security, and launch gates

All tests must run against the exact materialized node source and binary intended for release.

### Protocol and unit tests
- canonical serialization and hash golden vectors;
- unchanged Genesis and historical pre-activation block hashes;
- wrong Chain ID, invalid signatures, nonce gaps/replay, duplicate transactions;
- intrinsic gas, out-of-gas, revert, fee cap/tip cap, base-fee transitions;
- state root, transaction root, receipt root, bloom, and gas-used tampering;
- malformed/oversized payload, 257th transaction, payload over 2 MiB;
- deterministic BLOCKHASH window and timestamp/difficulty context;
- trie corruption, incomplete generation, crash at every publication step.

### Integration tests
- two independently configured nodes, separate disks and databases;
- both nodes validate the same sequence of BTC blocks containing EVM transfers and contract calls;
- compare block hashes, BTC UTXO roots, EVM state roots, receipt roots, receipts, logs, balances, nonces, and gas accounting after every block;
- restart both nodes and replay from durable storage; compare all commitments again;
- force a fork/reorg with EVM transfers and contract storage changes; verify exact rollback and replay;
- disconnect/reconnect peers and synchronize from genesis and from a verified snapshot;
- differential execution against an independent Ethereum client pinned to the exact same fork rules.

### Mandatory release gates
1. Production profile fully populated, reviewed, fingerprinted, and identical on all nodes.
2. Chain ID registration and RPC metadata verified; no placeholder endpoints.
3. All consensus and resource-limit tests pass.
4. Two-node P2P, restart, replay, and reorg tests pass on independent storage.
5. Historical BTC regression tests pass with unchanged pre-activation hashes and balances.
6. A reviewed hard-fork activation plan and rollback/recovery procedure are approved.
7. Only then may a separate explicit operator approval authorize merge, production deployment, and activation.

Until every gate passes, the implementation must fail closed on EVM-bearing production blocks. Keep token issuance, bridges, AMM swaps, staking, exchange trading, deposits, and withdrawals disabled.

## 12. Decisions still required before the profile can be frozen

The following are deliberately not guessed in this draft:

1. accepted EVM Chain ID (including registry acceptance);
2. activation height and hard-fork coordination policy;
3. EVM genesis allocation/deployment manifest and resulting state root;
4. exact Geth release and EVM fork schedule;
5. gas limit, elasticity, base-fee denominator/initial value, and maximum transaction fee policy;
6. fee-recipient policy and whether the base-fee burn / priority-fee credit proposal is accepted;
7. exact BLOCKHASH window and deterministic difficulty conversion;
8. PREVRANDAO behavior under the selected fork;
9. precompile allowlist and any chain-specific restrictions;
10. canonical binary commitment encoding, trie scheme, and snapshot format.

A profile missing any consensus-critical value must fail validation and must never be loaded as a production configuration.

## 13. Current implementation boundary (must be reconciled before coding)

The existing candidate work contains useful EVM transaction, execution, receipt, and paired-snapshot prototypes. However, the current reviewed node path still has an EVM fail-closed guard in `Chain.AddBlock`; P2P chain acceptance and durable store recovery rebuild the BTC chain through that path. The paired snapshot prototype is not, by itself, proof that the actual node's AddBlock, P2P, restart, and reorg paths publish BTC and EVM state atomically.

Therefore this specification does **not** claim that EVM is live or that the current node can yet accept EVM-bearing mainnet blocks. Implementation must close the actual node integration gap, not merely pass isolated prototype tests.

---
