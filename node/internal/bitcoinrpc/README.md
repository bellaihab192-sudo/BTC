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

The adapter refuses non-Mainnet nodes and nodes still in initial block download. It requires a wallet with private keys enabled, creates a funded PSBT using only the exact reserved outpoints supplied by the caller (`add_inputs=false`), directs change to the explicitly approved treasury change address, signs inside Bitcoin Core, finalizes, and checks the fee ceiling. `PrepareSigned` returns the exact finalized raw transaction and a TXID derived locally with `decoderawtransaction`; it never broadcasts. The caller must commit those exact bytes and TXID to PostgreSQL, then call `BroadcastPersisted` with a verifier that reads the committed row. The adapter refuses to broadcast if verification fails or if Bitcoin Core returns a different TXID. `TransactionStatus` reads wallet transaction confirmations and block inclusion through `gettransaction`.

## Operational safety

This adapter does not own account balances or approval state. The caller must complete an atomic platform-ledger reservation and a durable reserve-UTXO reservation before calling `CreateSignBroadcast`. It must persist the idempotency key, exact signed raw transaction bytes, and locally-derived TXID before broadcasting; the adapter now requires a durable-row verification callback immediately before `sendrawtransaction`. The worker must release ledger/UTXO reservations only through explicit failure or finality transitions. The confirmation observer must handle negative confirmations (conflicted/replaced transactions), reorgs, and the configured finality threshold.

Do not set `BITCOIN_MAINNET_BROADCAST_ENABLED=true` on the existing raw-transaction gateway as a substitute for this worker. Do not deploy with public RPC exposure. Do not store wallet passphrases or private keys in source control or client-side application code.

No live broadcast is performed by package tests.
