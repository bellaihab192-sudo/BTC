# V31 AMM Remote Reserve Signer Contract (v1)

## Scope and safety boundary

This contract is for native V31 AMM reserve UTXOs only. It is not the Bitcoin Core PSBT withdrawal signer and must not be reused for external Bitcoin withdrawals.

The node-side client lives in `internal/amm/reserve_signer.go`. It is fail-closed: an empty endpoint, bearer token, or configured reserve-owner address is an error. It accepts only `pool_swap` for the exact requested pool, derives reserve input indexes from the supplied canonical UTXO set, and checks that each reserve input belongs to the configured owner.

The client never accepts private keys. It verifies that the returned transaction preserves all outputs, metadata, input outpoints, and non-reserve signatures; verifies the reserve public key maps to the configured owner; and runs the normal V31 transaction input/signature validation before returning the signed transaction.

## HTTP contract

The node sends an authenticated JSON POST to:

`POST {AMM_SIGNER_URL}/v1/amm/sign`

Headers:
- `Content-Type: application/json`
- `Authorization: Bearer {AMM_SIGNER_TOKEN}`

Request:

```json
{
  "network_id": "btc-mainnet-v10",
  "request_id": "unique-random-hex",
  "pool_id": "canonical-pool-id",
  "expires_at": 1790000000,
  "transaction": { "inputs": [], "outputs": [], "amm_action": "pool_swap", "amm_pool_id": "canonical-pool-id" },
  "reserve_input_indexes": [0, 2]
}
```

Success response:

```json
{
  "transaction": {
    "inputs": [
      { "previous": { "txid": "…", "index": 0 }, "public_key": "hex-ed25519-public-key", "signature": "hex-ed25519-signature" }
    ],
    "outputs": [],
    "amm_action": "pool_swap",
    "amm_pool_id": "canonical-pool-id",
    "id": "recomputed-transaction-id"
  }
}
```

Non-200 responses are treated as signing failure. Responses are limited to 1 MiB. The node client uses a bounded timeout. HTTPS is required except for loopback test servers and private `.railway.internal` service DNS.

## Mandatory signer-side policy

The signer service must independently enforce all of the following. Node-side checks are defense in depth, not a substitute for signer authorization:

1. Authenticate the caller using a high-entropy secret stored only in Railway secret variables; never log authorization headers.
2. Accept only `btc-mainnet-v10`, the configured canonical pool allowlist, and `pool_swap`. Reject all other transaction actions.
3. Re-read canonical V31 UTXOs independently and verify every requested outpoint is unspent, tagged for the exact pool, and owned by the configured reserve public key.
4. Require every listed index to correspond to a reserve input. Do not sign arbitrary user inputs or outputs.
5. Validate the complete transaction against the current canonical pool state: asset pair, reserve totals, invariant, fee, minimum output/slippage, recipient, transaction expiry, nonce/replay protection, and per-swap limits.
6. Enforce a separate approval policy for any pool funding, liquidity addition/removal, pool closure, or reserve transfer. This endpoint must never sign those operations.
7. Persist the request ID and transaction digest before signing; make retries idempotent and reject a reused request ID with a different digest.
8. Keep the Ed25519 private key in KMS/HSM or an isolated signing service. Never store it in `wallet.json`, source code, Railway build arguments, or application logs.
9. Return only the signed transaction. Do not broadcast it. The node must submit it to normal consensus validation and peer propagation.
10. Audit every approval and signature with request ID, transaction ID, pool, input outpoints, canonical height/hash, policy result, and signer key identifier. Do not log private material.

## Deployment gates

The client and its unit tests do not constitute a deployed signer. Do not set AMM swaps or execution flags to true until:
- the isolated signer is deployed with the independent policy above;
- its public reserve owner matches canonical reserve UTXOs;
- the node is configured with `AMM_SIGNER_URL`, `AMM_SIGNER_TOKEN`, and `AMM_RESERVE_OWNER_ADDRESS`;
- a signed swap passes canonical validation on both V31 peers and both peers agree on block tip, pool reserves, and spent/created reserve outpoints;
- replay, expired request, wrong pool, wrong owner, modified output, and peer-loss tests pass.

The existing internal wallet implementation stores its Ed25519 private key as hex in `wallet.json`. It is not an acceptable production reserve signer.


## Node submission integration

The V31 node exposes an authenticated transaction relay endpoint:

`POST /api/v1/amm/swap/submit`

The caller must send the normal RPC token in `x-token` and a JSON body:

```json
{
  "pool_id": "canonical-pool-id",
  "transaction": {
    "inputs": [],
    "outputs": [],
    "amm_action": "pool_swap",
    "amm_pool_id": "canonical-pool-id"
  }
}
```

The transaction must already contain the trader's wallet signatures. The node snapshots canonical UTXOs, asks the configured isolated signer to sign only the pool reserve inputs, verifies the returned transaction, then revalidates it against the live chain/mempool before local admission and P2P relay.

Required Railway variables on both V31 node peers:
- `AMM_SIGNER_URL`
- `AMM_SIGNER_TOKEN`
- `AMM_RESERVE_OWNER_ADDRESS`

The node endpoint fails closed when any variable is missing. Do not set swap execution/readiness flags to true merely because these variables exist: the signer must be reachable and policy-compliant, the target pool must be funded in canonical UTXOs, and the two peers must accept and converge on the same swap.
