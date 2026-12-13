# Bitcoin Mainnet read-only observer

This is an isolated service. It does not mint, credit, sign, broadcast, or withdraw assets. A successful response is an observation only, never proof that a local-chain deposit has been credited.

## Required deployment variables

- `BTC_CORE_RPC_URL` (or legacy `BITCOIN_RPC_URL`): Bitcoin Core JSON-RPC URL. Use HTTPS for hosted RPC providers and keep it private.
- `BITCOIN_RPC_TOKEN`: QuickNode token sent in the `x-token` header; alternatively, use both `BTC_CORE_RPC_USER` and `BTC_CORE_RPC_PASSWORD` for Basic Auth.
- `OBSERVER_API_TOKEN`: high-entropy API bearer token.
- `BTC_BRIDGE_SCRIPTS`: comma-separated exact scriptPubKey hex values controlled by the approved custody setup. Arbitrary destinations are rejected.
- `BTC_MIN_CONFIRMATIONS`: positive integer observation threshold. This is an operator policy, not universal finality.
- `OBSERVER_JOURNAL_PATH`: optional append-only journal path; defaults to `/data/events.jsonl`.
- `BTC_SCAN_START_HEIGHT`: a non-negative Bitcoin Mainnet block height, or `tip` to initialize at the current synced Mainnet tip and monitor only future deposits. `tip` deliberately does not backfill or credit historical outputs; the chosen start height is persisted in the durable cursor.
- `OBSERVER_SCAN_CURSOR`: optional scan cursor path; defaults to `/data/scan-cursor.json`.

Mount a persistent Railway volume at `/data`; both the event journal and scan cursor must survive restarts.

The service checks chain name and the canonical Bitcoin Mainnet genesis hash at every status/observation request, rejects IBD nodes, verifies active-chain block association and a Bitcoin Core transaction inclusion proof, and uses integer satoshis.

## API

- `GET /healthz`: process health only; no credentials or RPC details.
- `GET /bridge/btc/status`: authenticated network and node status.
- `GET /bridge/btc/events`: authenticated latest durable observations, with no crediting effect.
- `GET /bridge/btc/reserve/utxos`: authenticated read-only snapshot of still-unspent outputs from the observer journal, checked individually with Bitcoin Core `gettxout`. It is deliberately limited to previously observed outputs paying configured `BTC_BRIDGE_SCRIPTS`; it is not a complete reserve inventory, proof of key control, spendability assessment, or withdrawal authorization.
- `POST /bridge/btc/observe`: authenticated JSON body `{"txid":"64-hex-character-txid","vout":0}`.

The background scanner polls Bitcoin Core every 30 seconds, processes up to 500 blocks per cycle, detects cursor-height reorganizations, rechecks observed event confirmations, verifies transaction inclusion proofs, and records only outputs paying an allowlisted script. Initial monitoring begins at `BTC_SCAN_START_HEIGHT`; when set to `tip`, the first cursor is anchored to the current synced Mainnet tip and historical deposits are intentionally excluded. The cursor is persisted after each processed block.

Send `Authorization: Bearer <OBSERVER_API_TOKEN>`. The observe endpoint only accepts a txid and output index. It does not accept a mint, credit, signing, withdrawal, or broadcast instruction.

## Explicit limitations

- The append-only JSONL journal persists the latest state per txid/vout and fsyncs each state transition. It requires a persistent volume. This is an observation journal, not a consensus ledger or deposit-credit system.
- No candidate-chain consensus credit rule is included.
- No custody signers, key management, or withdrawal executor are included.
- Bitcoin Core RPC proof verification depends on the configured node; production operation needs independently operated node infrastructure and monitoring.
- This service must remain read-only. Do not advertise it as a live bridge or accept funds on its basis.
