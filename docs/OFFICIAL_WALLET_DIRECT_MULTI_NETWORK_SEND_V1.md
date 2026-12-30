# Official Wallet — Direct Multi-Network Sending Contract (V1)

Status: implementation requirement; NOT a claim that these networks are currently enabled.
Scope: Android first, iOS parity afterwards. Bitcoin Mainnet only; no testnets.

## Non-negotiable routing

A send is always scoped to exactly one selected network and one native asset. The wallet must never route an external-chain transaction through the V31 node, an internal ledger, a bridge, a wrapped asset, a swap, or a custodial relayer.

| Wallet network | Transaction construction/signing | Broadcast destination |
|---|---|---|
| Bitcoin Mainnet V31 | V31-native transaction format and V31-compatible key | V31 Mainnet node/mempool |
| Bitcoin Core Mainnet (external Bitcoin) | Bitcoin consensus transaction, UTXO selection, script type, fee/vsize, change, sighash, secp256k1 signatures | Bitcoin Core Mainnet node/P2P network |
| Ethereum Mainnet | EIP-1559 or supported fee format, secp256k1, chainId 1, account nonce | Ethereum Mainnet RPC eth_sendRawTransaction |
| BNB Smart Chain Mainnet | BSC-compatible EVM transaction, secp256k1, chainId 56, account nonce | BSC Mainnet RPC eth_sendRawTransaction |

No transaction may be broadcast until the user has reviewed the exact network, asset, recipient, amount, network fee, and final transaction payload/hash and explicitly approved signing and broadcast.

## Address/network recognition

- Parse the address using the selected network's actual address codec and checksum rules; do not use a generic 0x means ETH heuristic.
- Bitcoin Core Mainnet must support standard mainnet address families (Base58Check P2PKH/P2SH and Bech32/Bech32m SegWit/Taproot as supported by the selected wallet key/script policy). Validate checksum, witness version/program, network prefix, and script compatibility.
- V31 addresses are a separate codec and must never be interpreted as Bitcoin Core addresses.
- Ethereum and BSC share EVM address syntax. The selected network and chainId must be verified independently; an address alone cannot distinguish ETH from BNB.
- Never silently convert, wrap, bridge, or change the selected asset/network to make an address appear valid. If an address is incompatible with the selected network, explain why and ask the user to select the intended network; do not send a malformed transaction.

## Key custody and compatibility

- V31's current Ed25519 identity is not a Bitcoin Core or EVM signing key. Do not reuse it, reinterpret it as secp256k1, or silently change its derivation.
- Bitcoin Core and EVM signing require secp256k1 and a documented, user-confirmed recovery/derivation format. Do not assume the existing V31 JSON private key is a BIP39 seed or that it can derive BIP44/BIP84/BIP86 keys.
- Before enabling external Bitcoin, implement and test import/restore for explicitly supported Bitcoin Core key formats and script policies. Keep keys encrypted locally using platform secure storage; never send seed/private keys to an RPC endpoint or log them.
- Before enabling ETH/BSC, establish an independently verified EVM key derivation/import path and chain-specific signing tests. Never use Ed25519 for EVM transactions.
- If the imported wallet cannot sign for a network, keep that network's send control disabled and give a clear explanation. Do not fabricate a transaction or claim it was sent.

## Direct Bitcoin Core Mainnet send lifecycle

1. Verify the selected chain is Bitcoin Mainnet using the configured Core node's getblockchaininfo (chain=main, expected genesis hash) and confirm node readiness. Reject testnet, signet, regtest, and unknown chains.
2. Read the sender's UTXOs and script policy from the trusted Bitcoin Core node. Select only confirmed, unspent, wallet-owned UTXOs; exclude immature coinbase outputs and locked/reserved outputs.
3. Estimate fee using node fee estimation and transaction virtual size. Construct a standard transaction with correct inputs, recipient output, change output, dust rules, and appropriate sighash. Show exact fee and change to the user.
4. Sign locally with the matching secp256k1 key. Verify every input signature and the final transaction locally before broadcast.
5. Broadcast the raw transaction to Bitcoin Core Mainnet (sendrawtransaction) or directly over Bitcoin P2P. The transaction must enter Bitcoin Core's mempool; no V31 endpoint, bridge contract, internal reserve, or intermediary ledger is involved.
6. Persist the txid and selected chain identity locally. A timeout after broadcast is ambiguous: query the txid/mempool before offering another broadcast; never auto-resubmit a potentially accepted transaction.
7. Track mempool/confirmation state from Bitcoin Core and its canonical chain. Report 0 confirmations while unconfirmed, then update on each new block. Handle eviction, replacement-by-fee, conflicts, reorgs, and dropped transactions without presenting them as final.
8. Refresh the recipient's balance from Bitcoin Core's own chain/indexer data (or the recipient wallet's own sync), distinguishing confirmed and unconfirmed balance. Do not claim to mutate another person's wallet; the recipient wallet updates when it synchronizes the same Bitcoin network.
9. Define finality as a clearly displayed configurable confirmation policy (default product target: 6 confirmations), not as a guarantee against all future reorgs. Keep tracking after app restart and never erase tx history on transient RPC errors.

## EVM lifecycle (Ethereum and BSC separately)

- Read and verify eth_chainId on every selected endpoint (1 for Ethereum, 56 for BSC); verify genesis/network identity and endpoint TLS.
- Fetch pending nonce, gas estimate, base fee/priority fee or supported legacy gas price, and native balance from the selected chain.
- Build and locally sign a chain-bound transaction; verify sender recovery, nonce, chainId, destination, value/data, gas limit and fees before confirmation.
- Broadcast only to that chain's RPC using eth_sendRawTransaction; persist the returned hash and never broadcast through V31.
- Poll eth_getTransactionReceipt, block number/hash, and canonicality; account for dropped/replaced transactions and reorgs. Refresh recipient balance using eth_getBalance or token balanceOf on the same chain. Ethereum and BSC balances must never be mixed.

## Endpoint security and architecture

- Do not embed privileged Bitcoin Core RPC credentials, wallet passwords, or unrestricted node credentials in the mobile app.
- Prefer a narrowly scoped, authenticated transport to the user's own Bitcoin Core node for read/broadcast operations, or a direct P2P broadcast implementation with independent chain data. Any transport gateway is not a bridge or custodian and must not sign, rewrite, custody, or reroute transactions; the raw transaction must be validated and accepted by Bitcoin Core Mainnet itself.
- Pin expected network identity; reject endpoint changes, redirects, TLS downgrade, wrong chain IDs, and stale/inconsistent chain data.
- Keep separate clients, codecs, transaction models, signing adapters, confirmation trackers, and balance providers per chain. Shared UI must not imply shared transaction formats.

## Release gates

A network is not supported until all of the following pass:
- official address/transaction/signature test vectors and negative cases;
- unit tests for fee calculation, UTXO/nonce selection, dust, change, overflow, and network mismatch;
- local node integration tests and two-node propagation tests;
- no-broadcast preview/review tests and explicit approval tests;
- broadcast, txid lookup, confirmation progression, restart recovery, reorg, replacement/conflict, and recipient balance refresh tests;
- Android supported-device instrumentation and iOS parity tests;
- independent security review and signed release artifact verification.

Until those gates pass, label the network in development and disable its send action. A successful HTTP response alone is not proof of confirmation or recipient balance update.