# EVM read-only observer

This service is an observation component, not a bridge. It does not custody assets, credit the project-chain ledger, sign transactions, or withdraw funds.

## Required configuration

- `EVM_STATE_FILE`: required path on a mounted persistent volume (for Railway, mount a volume at `/data` and set `/data/evm-state.json`). The service refuses to start without it. One service instance must own this file; do not scale replicas.\n- `EVM_RPC_URL`: HTTPS JSON-RPC endpoint for exactly one EVM network.
- `EVM_EXPECTED_CHAIN_ID`: expected decimal chain ID.
- `EVM_EXPECTED_GENESIS_HASH`: expected 32-byte genesis block hash, including `0x`.
- `EVM_TOKEN_CONTRACTS`: comma-separated, verified ERC-20 contract addresses.
- `EVM_DEPOSIT_ADDRESSES`: comma-separated, controlled deposit addresses.
- `OBSERVER_API_TOKEN`: bearer token required by `POST /scan`.
- `PORT`: optional; defaults to 8080.
- `EVM_RPC_TOKEN`: optional provider token sent as `x-api-key`.
- `EVM_MIN_CONFIRMATIONS`: optional positive integer; defaults to 12.

Configure a separate instance and verified values for Ethereum and BNB Smart Chain. Never reuse a chain ID/genesis pair across networks.

## Endpoints

- `GET /healthz`: process health only; does not prove RPC/network health.
- `GET /status`: verifies the RPC chain ID and genesis hash.
- `POST /scan`: authenticated bounded scan; JSON body: `{"from_block":"0x...","to_block":"0x..."}`.

The scanner only recognizes ERC-20 `Transfer(address,address,uint256)` logs for allowlisted contracts and recipient addresses. Amounts are returned as integer base units. A `confirmed_observation` only means the configured confirmation threshold was reached; it is not a protocol-finality proof and never creates a ledger credit.

## Release blockers

Before any value-bearing integration: add durable event/cursor persistence, replay/idempotency and reorg reconciliation, independent RPC verification, asset/decimal registry, candidate-chain credit consensus rules, audited signer custody and withdrawal executor, and end-to-end security review. No live transfer should be enabled before those gates pass.
