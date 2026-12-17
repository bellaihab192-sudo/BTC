# EVM deposit observer (read-only)

This is an isolated observer for Ethereum Mainnet (chain ID 1) and BNB Smart Chain (chain ID 56). It does not modify the Bitcoin node, sign transactions, credit user balances, mint assets, or enable withdrawals.

## Required Railway variables

- `ETH_RPC_URL`: trusted Ethereum mainnet JSON-RPC endpoint.
- `ETHEREUM_GENESIS_HASH`: expected Ethereum Mainnet genesis block hash (32-byte hex); startup refuses an endpoint with a different genesis hash.
- `BNB_RPC_URL`: trusted BNB Smart Chain mainnet JSON-RPC endpoint.
- `BNB_GENESIS_HASH`: expected BNB Smart Chain genesis block hash (32-byte hex); startup refuses an endpoint with a different genesis hash.
- `EVM_DEPOSIT_ADDRESS`: one 20-byte EVM deposit address to monitor.
- `OBSERVER_API_TOKEN`: strong random bearer token for the protected API.

Optional:
- `ETH_TOKEN_CONTRACTS`: comma-separated allowlisted ERC-20 contract addresses.
- `BNB_TOKEN_CONTRACTS`: comma-separated allowlisted BEP-20 contract addresses.
- `ETHEREUM_START_BLOCK`, `BNB_START_BLOCK`: required first block numbers on a fresh journal. The process refuses to start without them to prevent an accidental scan from genesis. Choose a block no later than the first deposit you need to observe.
- `EVM_MIN_CONFIRMATIONS`: confirmations required before a block is scanned (default 12).
- `EVM_JOURNAL_PATH`: durable journal path (default `/data/evm-events.json`).

Mount a persistent Railway volume at `/data`.

## API

- `GET /healthz` (public): liveness only.
- `GET /bridge/evm/status` (Bearer token): observer cursors and event count.
- `GET /bridge/evm/events` (Bearer token): observed native transfers and allowlisted token Transfer logs.

## Important limitations

The scanner stores per-chain cursors and recent block hashes. On a detected reorganization it searches the retained 128-block window for a canonical ancestor; if none is found, it stops and requires manual reconciliation instead of silently trusting stale observations.

The scanner validates each token log against the exact block returned by the RPC: the log transaction hash must exist in that block's transaction list, the contract and block hash must match, the block number must match, the Transfer event must have exactly three topics, and the amount must be exactly one 32-byte uint256 word. Log indexes are parsed as integers and normalized before event identity is created. If a persisted cursor has no corresponding retained block hash, the scanner halts for manual reconciliation rather than continuing without a reorganization check.

Events are observations only. The API always reports `credit_created: false` and `withdrawal_enabled: false`. Before any real deposits can be credited, the application needs authenticated deposit-address ownership/account binding, a durable idempotent ledger integration, explicit token metadata/decimals, reconciliation and operational controls. Do not advertise deposits as spendable or enable withdrawals based only on these observations. Withdrawal signing and broadcasting must be implemented separately with isolated key custody and policy controls; this observer needs no private key.


## Ledger and account-ownership safety gate

The journal is an idempotent observation store, not a customer balance ledger. It rejects a repeated event identifier if the payload differs, writes through a synced temporary file before atomic rename, and syncs the containing directory. These measures improve crash consistency but do not replace a transactional database or independent backups.

The current configuration monitors one shared `EVM_DEPOSIT_ADDRESS` per observer. A transfer to that shared address cannot identify which customer owns the funds. Do not allocate such an event to a user, display it as spendable, or accept withdrawals against it. Customer credit requires a unique address or verifiable per-deposit memo, authenticated account ownership binding, a transactional ledger with a unique constraint on (chain_id, tx_hash, log_index), asset/decimal allowlists, canonicality and confirmation reconciliation, and audited withdrawal authorization. The observer API bearer token is service-to-service authentication, not end-user identity.

Current status remains observation-only: no customer account binding, no balance credit, no signing, and no withdrawals.
