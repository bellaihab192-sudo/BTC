# Bitcoin Core Mainnet withdrawal adapter

This package is the direct Bitcoin Core wallet-RPC adapter for the external Bitcoin Mainnet withdrawal worker.

## RPC configuration

The application service and Bitcoin Core service must communicate over Railway private networking or HTTPS. Do not expose port 8332 publicly.

Required runtime values for the worker integration:

- `BITCOIN_CORE_RPC_URL`: Bitcoin Core RPC base URL, without embedded credentials or a wallet path.
- `BITCOIN_CORE_RPC_USER`: dedicated least-privilege RPC username.
- `BITCOIN_CORE_RPC_PASSWORD`: RPC password stored as a Railway secret.
- `BITCOIN_CORE_WALLET`: loaded Bitcoin Core wallet name.
- `BITCOIN_MAINNET_MAX_FEE_SATS`: per-withdrawal maximum miner fee, in satoshis.
- `BITCOIN_MAINNET_FEE_RATE_SAT_VB`: fee rate, in sat/vB.

The adapter refuses non-Mainnet nodes and nodes still in initial block download. It requires a wallet with private keys enabled, creates a funded PSBT, signs inside Bitcoin Core, finalizes, checks the fee ceiling, and broadcasts with `sendrawtransaction`. `TransactionStatus` reads wallet transaction confirmations and block inclusion through `gettransaction`.

## Operational safety

This adapter does not own account balances or approval state. The caller must complete an atomic platform-ledger reservation and a durable reserve-UTXO reservation before calling `CreateSignBroadcast`. It must persist the idempotency key and execution state before broadcasting, persist the returned TXID immediately, and release ledger/UTXO reservations only through explicit failure or finality transitions. The confirmation observer must handle negative confirmations (conflicted/replaced transactions), reorgs, and the configured finality threshold.

Do not set `BITCOIN_MAINNET_BROADCAST_ENABLED=true` on the existing raw-transaction gateway as a substitute for this worker. Do not deploy with public RPC exposure. Do not store wallet passphrases or private keys in source control or client-side application code.

No live broadcast is performed by package tests.

## Internal sign-only HTTP adapter

The node exposes `POST /internal/bitcoin-mainnet/withdrawals/sign` for the exchange withdrawal worker. It requires both the node's normal `x-token` authentication and a separate `x-bitcoin-signer-token` matching `BITCOIN_MAINNET_SIGNER_API_TOKEN`.

Required private Railway service variables:
- `BITCOIN_CORE_RPC_URL`
- `BITCOIN_CORE_RPC_USER`
- `BITCOIN_CORE_RPC_PASSWORD`
- `BITCOIN_CORE_WALLET`
- `BITCOIN_MAINNET_SIGNER_API_TOKEN`

Request fields: `destination`, `amount_sats`, `max_fee_sats`, `fee_rate_sat_vbyte`, and `reserved_inputs` (the exact `txid`/`vout` list returned by the database reservation step).

The endpoint calls `CreateSignReservedPSBT`, refuses non-Mainnet/IBD and watch-only wallets, enforces the fee ceiling and exact input set, then returns finalized raw transaction bytes and the locally decoded TXID. It always returns `broadcast: false`. The exchange worker must persist both values using `persist_bitcoin_mainnet_signed_withdrawal` before any broadcast path is considered. Keep this endpoint private; never put either token in browser code.

## Private Bitcoin Mainnet withdrawal broadcast endpoint

The node exposes `POST /internal/bitcoin-mainnet/withdrawals/broadcast` for the custody broadcaster only. It accepts the exact persisted `raw_tx_hex` and `expected_txid`, re-decodes the raw transaction locally, checks that the decoded TXID matches the persisted value, and then calls Bitcoin Core `sendrawtransaction`.

It is fail-closed by default. The endpoint returns 503 unless `BITCOIN_MAINNET_WITHDRAWAL_BROADCAST_ENABLED=true`, and it additionally requires the separate `x-bitcoin-broadcast-token` matching `BITCOIN_MAINNET_BROADCAST_API_TOKEN`. Configure the token only on private Railway services; never expose it to browsers. This endpoint does not approve withdrawals, select UTXOs, or persist database state. The custody broadcaster must read only signed-persisted executions, durably record the RPC acknowledgement via `mark_bitcoin_mainnet_withdrawal_broadcast`, and implement recovery for an ambiguous RPC timeout before it is enabled.

No broadcast is enabled by this code change.

## Chainstack Bitcoin Mainnet RPC

Set `BITCOIN_RPC_URL` on the private Railway service to the authenticated HTTPS Bitcoin Mainnet endpoint supplied by Chainstack. The existing `/api/v1/bitcoin/mainnet/status` and signed-raw-transaction broadcast gateway use this variable (with the legacy QuickNode variable retained only as a fallback). Keep the endpoint credential in Railway variables; never put it in source control, client code, logs, or a public response.

Chainstack provides Bitcoin Core JSON-RPC over HTTPS for chain status, block/transaction reads, fee/mempool queries, and `sendrawtransaction` of an already signed transaction. It does not provide the application's custody private keys or a wallet RPC signer. The separate private signer path therefore still requires an independently controlled Bitcoin Core wallet/signing service; do not point `BITCOIN_CORE_RPC_URL` at a Chainstack shared RPC endpoint and assume wallet signing is available.
