# Bitcoin Mainnet Observer — Read-only MVP Specification

**Release state: specification only. This is not a running observer and does not create bridge deposits.**

## Objective

The first implementation is a read-only Bitcoin Mainnet observer. It may report observations for operator review, but it must never sign, broadcast, mint candidate-chain assets, or mark a deposit spendable.

## Node connection

Use an operator-controlled Bitcoin Core full node over authenticated JSON-RPC on a private network. Do not expose RPC publicly. Keep the RPC username/password in the deployment secret store, never in Git.

Required startup checks:

- Call `getblockchaininfo` and require `chain = main`.
- Record the configured Bitcoin genesis hash and compare it to the canonical Bitcoin Mainnet genesis hash compiled into the adapter configuration.
- Require initial block download to be false and record best height, best block hash, and chainwork.
- Refuse startup if the network identity does not match. Never silently fall back to testnet, signet, or regtest.

## Read-only observation flow

For an operator-supplied candidate txid:

1. Validate txid as exactly 64 hexadecimal characters.
2. Fetch the raw transaction and its block association from the Bitcoin Core node.
3. Fetch the containing block header and verify it is on the node's active best chain.
4. Obtain a transaction inclusion proof with `gettxoutproof` and verify it with `verifytxoutproof`.
5. Independently parse the raw transaction and enumerate outputs. Match the exact expected scriptPubKey, not a display address string.
6. Convert the output value from integer satoshis. Never use floating-point arithmetic.
7. Compute confirmations from the active best-chain height and containing block height. Treat zero confirmations as unconfirmed.
8. Persist the observation as `observed_unfinalized` or `observed_confirmed`, including network identity, txid, vout, block hash, block height, amount in satoshis, scriptPubKey, observation time, and confirmation count.
9. Re-check the block hash against the active chain on every refresh. If it is no longer active, mark the observation `reorged`; do not credit it.

The event identity must be unique on (Bitcoin Mainnet genesis identity, txid, vout). Repeated scans must update the same event, never create duplicate credit intents.

## Important proof limitation

Bitcoin Core's `verifytxoutproof` verifies that the proof commits to a transaction in a block and that the block is in that node's best chain. It does not by itself make an untrusted RPC provider trustworthy, prove the destination script is the bridge's, or establish an adequate confirmation/finality policy. The observer therefore connects to an independently operated full node, verifies network identity, checks the output script, and tracks reorganizations. A trust-minimized bridge would additionally need a consensus-validating light client on the candidate chain or an audited threshold-custody model.

## Suggested read-only API (not implemented)

- `GET /bridge/btc/status`: configured network identity, node sync state, best height/hash, observer health; never return credentials.
- `POST /bridge/btc/observe`: accept txid and expected output script; return observation state only.
- `GET /bridge/btc/observations/{event_id}`: return current confirmation/reorg state.
- `GET /bridge/btc/observations`: paginated operator audit view.

All routes must be authenticated and rate-limited. The observe endpoint must reject any request containing a requested mint, credit, withdrawal, signing, or broadcast action.

## Confirmation policy

Do not hard-code an arbitrary number of confirmations as universal finality. The policy must be documented, configurable by operators, and conservative for the asset value and custody model. The UI must distinguish:

- `unconfirmed`: zero confirmations; not eligible for any credit.
- `confirming`: included in active chain but below the configured threshold.
- `confirmed_observation`: meets the observation threshold; still not a candidate-chain credit.
- `reorged`: block detached from active chain; observation invalidated.
- `node_unavailable` / `network_mismatch`: no deposit status may be inferred.

## Test requirements before implementation

- Wrong network (testnet/signet/regtest) is rejected.
- Malformed txid and missing transaction are rejected.
- Valid proof for a transaction in a stale/non-best-chain block is rejected.
- Wrong output script and wrong vout are rejected.
- Duplicate scan is idempotent.
- A simulated reorg changes state to `reorged`.
- RPC timeout, authentication failure, and node disagreement fail closed.
- No code path signs, broadcasts, or creates candidate-chain credit.

## Activation boundary

This observer is only a data source. A verified deposit-credit state machine, custody/signing policy, candidate-chain consensus changes, withdrawal path, reserve reconciliation, and independent audit are separate mandatory milestones. Until those are complete, deposits and withdrawals remain disabled.
