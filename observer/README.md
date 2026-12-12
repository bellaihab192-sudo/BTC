# BTC Mainnet read-only observer

Standalone Go service. It never signs, broadcasts, mints, or submits transactions.

## Required environment

- `BITCOIN_RPC_URL`: private Bitcoin Core JSON-RPC URL.
- `BITCOIN_RPC_USER` and `BITCOIN_RPC_PASSWORD`: RPC credentials.
- `OBSERVER_API_TOKEN`: bearer token protecting `/status` and `/observe`.
- `OBSERVER_CONFIRMATIONS`: optional minimum confirmation count (default 6).

For self-hosted Bitcoin Core, do not expose RPC to the public internet; prefer a private network. A managed HTTPS RPC provider such as QuickNode is supported, and its endpoint URL must be stored as a sealed Railway variable. The observer refuses startup checks unless the node reports `chain=main` and the canonical Mainnet genesis hash. `/health` reports process health only; `/status` checks live node identity/sync. `POST /observe` requires JSON `{ "txid":"64 hex", "block_hash":"64 hex", "vout":0, "script_pub_key":"hex" }`; the supplied block hash lets Bitcoin Core retrieve confirmed transactions without requiring `txindex=1` and only reports an observation. It does not credit the candidate chain.

Deploy this folder as a separate Railway service with root directory `/observer`. Do not configure it with the candidate-chain RPC. Keep credentials in Railway variables, never in Git.
