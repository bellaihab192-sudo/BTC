# BTC Official Wallet — implementation status

## Included in this release
- Same-origin wallet page at `/wallet`.
- Browser-generated Ed25519 keypair matching the current node address derivation (`btc` + SHA-256(public key) hex).
- Password-encrypted backup: PBKDF2-HMAC-SHA256 (310,000 rounds) + AES-256-GCM.
- Backup import, address display/copy, and live node balance/UTXO lookup.
- `GET /api/v1/wallet/balance?address=...` returns node height, balance in satoshis, and UTXOs.
- Browser-side Ed25519 transaction construction and signing; only signed transaction JSON is sent to `POST /tx`.
- Local node mempool validation and duplicate-input conflict rejection.
- Link from the swap page.

## Not enabled / must not be represented as available
- Browser transaction building and Ed25519 signing/submission flow.
- External-chain key derivation and transaction signing (Ethereum, Solana, XRP, BNB Chain, etc.).
- Cross-chain bridges, verified deposits/withdrawals, atomic swaps, and funded swap pools.
- Peer-to-peer mempool relay, persistent mempool, transaction history/confirmation tracking, and production fee policy.
- Coinbase maturity and remaining consensus hardening before any public mainnet.
- Hardware wallet integration, multisig, recovery phrase standard, independent security audit.

## Release gates before real funds
1. Specify and freeze wallet derivation, address checksum/versioning, and network separation.
2. Implement transaction construction with fee estimation, change, UTXO locking, signing and broadcast; test against consensus vectors.
3. Add encrypted local persistence, auto-lock, phishing-resistant address verification, backup/recovery tests, and hardware-wallet support.
4. Implement chain-specific adapters and independently audited bridge/DEX contracts; never imply universal support by listing token symbols.
5. Complete threat modeling, external audit, reproducible builds, testnet soak, incident response and key-management review.

## V4 — Wallet history and confirmation visibility

Implemented in this source package:
- `GET /api/v1/wallet/history?address=...` derives confirmed history from block transactions and pending entries from the local mempool. Each entry reports status, height, confirmations, sent/received satoshis, and estimated fee when previous outputs are available.
- `GET /api/v1/tx?txid=...` looks up a transaction in confirmed blocks or the local mempool.
- The wallet page renders pending versus confirmed entries and confirmation counts.

Limitations: this is a node-local history view, not an SPV proof or independently indexed explorer. Pending child transactions and full reorg reconciliation are not yet supported. The current prototype still needs chain-state locking, durable mempool persistence/reconciliation, peer discovery, authenticated/abuse-resistant P2P, and independent security review before public funds or a public mainnet are considered safe.

## V5 node persistence milestone

- Accepted pending transactions are atomically persisted in `mempool.json`.
- Startup restores only transactions that pass current chain validation and
  conflict checks; invalid/stale candidates are excluded.
- Transactions mined into a block are removed from the persisted pool.
- `GET /api/v1/node/mempool` reports local persistence status.
- This does not create global mempool consensus or solve all reorg races. A
  production release still requires reorg-driven pool reconciliation, peer
  authentication/rate limits, bounded resource policies, and external audit.


## V8 coinbase maturity

The wallet API now reports both total confirmed balance and spendable balance. Coinbase UTXOs are unavailable until 100 blocks have elapsed; the wallet filters them before coin selection and the node independently enforces the same consensus rule.


## V9 native reserve ownership milestone

Liquidity deposits and withdrawals are now address-bound by consensus transition validation: all operation inputs must have one owner, deposit outputs cannot redirect reserves to another address, and withdrawal outputs must return to the reserve owner. The node exposes a deterministic owner index at `/api/v1/liquidity/owners?pool_id=...`, derived from current canonical reserve UTXOs. This is deliberately not described as transferable LP shares: transferable shares, proportional share accounting, fee distribution, swap execution, and full reorg/accounting audits remain future work.
