# V31 Bitcoin Core Mainnet PSBT signing API

The exchange withdrawal signer calls the V31 node API. V31 is the API boundary and delegates PSBT operations to a dedicated Bitcoin Core Mainnet reserve wallet over authenticated Bitcoin Core JSON-RPC. This is not the V31 chain's Ed25519 wallet: those keys cannot sign Bitcoin transactions.

## Endpoint

`POST /api/v1/bitcoin/mainnet/withdrawals/sign`

Headers:
- `Content-Type: application/json`
- `X-Token: <V31 RPC_AUTH_TOKEN>` — required by the node's outer RPC authentication middleware.
- `X-Bitcoin-Signer-Token: <shared high-entropy token>` — dedicated signing authorization, checked in constant time by this endpoint.

Both tokens are required. The exchange worker sends `X-Token` from `BTC_NODE_RPC_TOKEN` (falling back to `RPC_AUTH_TOKEN`) and `X-Bitcoin-Signer-Token` from `BITCOIN_MAINNET_SIGNER_API_TOKEN`. These are separate credentials and must be configured to match the V31 service.

Request body:
```json
{
  "network": "bitcoin-mainnet",
  "destination": "bc1...",
  "amount_sats": 100000,
  "max_fee_sats": 2000,
  "fee_rate_sat_vbyte": 1,
  "reserved_inputs": [{"txid": "<64-hex-txid>", "vout": 0}]
}
```

V31 obtains the change address only from `BITCOIN_CORE_CHANGE_ADDRESS`; the caller cannot choose an arbitrary change output.

The handler:
1. Requires the shared signer token using constant-time comparison.
2. Requires a Bitcoin Core wallet RPC URL, dedicated RPC credentials, and wallet name.
3. Confirms `getblockchaininfo.chain == "main"` and that initial block download is complete.
4. Confirms the configured reserve wallet is loaded and unlocked when encrypted.
5. Calls `walletcreatefundedpsbt` with `add_inputs=false` and exactly the database-reserved outpoints.
6. Calls `walletprocesspsbt` and `finalizepsbt`.
7. Calls `decoderawtransaction` and checks that the finalized transaction spends exactly the reserved outpoints, pays the exact approved satoshi amount to the destination, and has no output other than the configured reserve change address.
8. Returns `txid`, `raw_tx_hex`, `fee_sats`, and `broadcast:false`.

The endpoint never calls `sendrawtransaction`. The existing broadcaster remains a separate stage and must persist the TXID/raw bytes before broadcast.

## V31 environment

- `BITCOIN_MAINNET_SIGNER_API_TOKEN`: random token of at least 32 characters shared only with the exchange withdrawal worker.
- `BITCOIN_CORE_RPC_URL`: Bitcoin Core RPC URL. Credentials require HTTPS or private Railway networking.
- `BITCOIN_CORE_RPC_USERNAME`
- `BITCOIN_CORE_RPC_PASSWORD`
- `BITCOIN_CORE_WALLET_NAME`: loaded reserve wallet name.
- `BITCOIN_CORE_CHANGE_ADDRESS`: active reserve change address owned by that wallet.

The exchange withdrawal worker must call the V31 node's private service URL at `/api/v1/bitcoin/mainnet/withdrawals/sign`, using the same token in `X-Bitcoin-Signer-Token`.

Do not place RPC credentials or the signer token in the website, Android app, public configuration, or source control. Keep all signing, broadcasting, and observer worker feature flags disabled until the Bitcoin Core Mainnet wallet, reserve descriptors, private RPC connectivity, database UTXO reservations, and finality observer are verified. A green test suite is not evidence of a live funded reserve wallet.
