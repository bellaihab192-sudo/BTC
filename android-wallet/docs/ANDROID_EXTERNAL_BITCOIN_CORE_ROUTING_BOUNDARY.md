# Android wallet network-routing boundary

Status: implementation requirements; not a claim that external Bitcoin Core sending is complete.

## Two different ledgers

The V31 chain is the project's independent ledger. Its current Android transaction format uses:
- V31 addresses of the form `btc` + 64 lowercase hex characters;
- Ed25519 public keys and signatures;
- V31's JSON transaction model and V31 node API.

External Bitcoin Core Mainnet is a different ledger. Its standard addresses include Base58Check P2PKH (`1...`), P2SH (`3...`) and SegWit Bech32/Bech32m (`bc1...`). It requires Bitcoin transaction serialization, Bitcoin script validation, UTXO selection from Bitcoin Core, fee estimation, secp256k1 ECDSA/Schnorr signing as appropriate, and Bitcoin Core RPC broadcast.

A V31 transaction is not a Bitcoin transaction. A V31 Ed25519 signature cannot authorize a Bitcoin Core UTXO spend. A V31 address is not a Bitcoin Core address, and a Bitcoin Core address must never be passed to the V31 transaction endpoint.

## Current Android implementation boundary

- `V31TransactionClient` is only for the independent V31 chain.
- `BitcoinCoreWif` validates Mainnet WIF import material but explicitly does not derive addresses or sign Bitcoin transactions.
- `BitcoinCoreMainnetRpc` verifies the Bitcoin Core Mainnet chain/genesis, broadcasts already-signed raw transaction bytes, and queries transaction confirmation state. It does not construct or sign transactions.
- The current Android UI send flow invokes `V31TransactionClient`, not the external Bitcoin Core RPC client. Therefore it is not an external Bitcoin Core wallet send implementation.

## Required work before enabling external Bitcoin Core send

1. Select the external Bitcoin Core network explicitly in the UI; do not infer an external network solely from a string prefix.
2. Import/derive the corresponding Bitcoin key/address type safely. WIF decoding alone is insufficient; support explicit script types and verify derived address ownership.
3. Query Bitcoin Core UTXOs for the selected wallet/script and independently validate outpoints, amounts, scripts, confirmations, coinbase maturity and spent status.
4. Estimate fees from the connected Mainnet node; never silently use a zero fee or invent a fee rate.
5. Build canonical Bitcoin transaction bytes and sign the exact sighash with secp256k1 for the supported script type. Verify every input signature locally before broadcast.
6. Show network, script/address type, amount, fee, change, inputs and final destination for user confirmation.
7. Broadcast only the fully signed raw transaction to the selected Bitcoin Core Mainnet node; verify the returned TXID against the locally calculated TXID.
8. Track mempool/confirmation/reorg state using the same external node and refresh the recipient's external-chain balance only from verified chain data.
9. Keep external transaction history and balances separate from V31 balances. Never represent a broadcast/mempool transaction as confirmed.

## Safety gate

Do not enable external Bitcoin Core sending or label it available until the complete construction, signing, verification, broadcast and confirmation path is implemented and tested against Bitcoin Core Mainnet-compatible regtest fixtures or deterministic test vectors first, followed by read-only Mainnet verification. Do not broadcast test vectors or fabricated transactions to Mainnet. Never place wallet private keys in a remote API, Railway service, logs, analytics, or crash reports.
