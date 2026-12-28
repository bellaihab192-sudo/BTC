# Universal Multi-Network Send — Product and Protocol Contract (V1)

## Product requirement

The official wallet is a multi-network wallet. A recipient does not need an account, registration, allow-list entry, or ownership proof in the platform. The sender may enter a destination address for any network that the wallet explicitly supports. The wallet identifies or asks the sender to select the destination network, constructs a transaction native to that network, signs it with the correct account/key, submits it through that network's adapter, and tracks the resulting transaction.

Accept all addresses means accepting external recipients on supported networks without recipient registration. It does not mean that one V31 transaction, one signature, or one fee model can be broadcast unchanged to every blockchain.

## Required send flow

1. Accept the destination address as entered; do not require the recipient to be a platform user or pre-registered.
2. Resolve the destination network from an explicit network selection or an unambiguous network/address match. If the address is ambiguous (for example, the same hexadecimal address format on multiple EVM chains), require network selection before signing. Never guess.
3. Show the selected network, asset, recipient, amount, estimated network fee, and source account for confirmation.
4. Construct the transaction with that network's canonical transaction format and chain identifier.
5. Sign locally with the source account's key using the network's approved signing algorithm and derivation scheme. Never send private keys or seed material to the server.
6. Submit through the matching network adapter and return the network transaction hash and broadcast status.
7. Track confirmation/finality and update the sender's history and any locally watched recipient balance where available. Do not claim finality from mempool acceptance.
8. Fail closed on unsupported networks, invalid network-specific addresses, wrong-chain assets, unavailable RPCs, insufficient funds, fee estimation failure, or signature mismatch. Explain the exact reason; do not silently redirect funds.

## Adapter boundary

Each supported network must implement an isolated adapter with:
- networkId, chain/genesis identity verification, address parser/checksum, native asset and token metadata;
- account/key compatibility and signing implementation;
- balance/nonce or UTXO selection as appropriate;
- fee estimation and transaction construction;
- local signing, raw transaction serialization, broadcast, transaction lookup, and confirmation/finality tracking;
- chain-specific replay protection and replacement/cancellation semantics where supported;
- tests against canonical vectors and a live or controlled network endpoint.

The router selects an adapter only after network resolution. It must never pass an EVM address to the V31 UTXO validator or treat a V31 address as an Ethereum/BNB address.

## Initial network registry

- **Bitcoin Mainnet V31 (native BTC):** use the V31 UTXO model, btc address derivation, Ed25519 signing contract, maturity/UTXO rules, and V31 transaction serialization/ID rules. This is the authoritative native BTC implementation.
- **Ethereum Mainnet (ETH and supported ERC-20 assets):** EVM account/nonce/gas/chain-ID transaction construction and EVM-compatible signing; verify chain ID and genesis/endpoint identity before signing.
- **BNB Smart Chain Mainnet (BNB and supported BEP-20 assets):** EVM-compatible transaction construction with BSC chain ID 56 and BSC-specific endpoint/chain identity checks; asset contracts must be allowlisted by verified official metadata, not inferred from a ticker or logo.

Additional networks may be added only by implementing and testing a complete adapter. A bridge or wrapped asset transfer is a distinct route with explicit source and destination transactions, bridge contract verification, fees, finality, and failure/refund handling; it must not be represented as a direct native transfer.

## Recipient policy

- No platform account, address registration, whitelist, or proof of recipient ownership is required.
- Address validity is checked against the chosen destination network's canonical rules. A checksum/format check is not a claim that the address exists or that the recipient controls it.
- For ambiguous address formats, require an explicit network selection; never silently choose.
- The wallet may send to any valid external recipient on a supported network, subject only to source balance, network protocol rules, fees, and security checks.

## Security and release gates

- Never weaken V31 consensus validation to accept foreign-chain address formats.
- Never broadcast a transaction until the sender reviews and approves the exact network, asset, destination, amount, and fee.
- Do not claim all networks until each listed adapter has end-to-end signing, broadcast, transaction tracking, test vectors, and independent security review.
- Keep the existing Android PR Draft until send flows and release requirements are implemented and verified. Android and iOS must share protocol vectors and equivalent safety behavior.
- No private key, mnemonic, seed, or decrypted key bytes may leave the device.
- A successful RPC submission means accepted by the node/mempool only; confirmation and finality are separate states.

## Acceptance tests

1. Send V31 BTC to an unregistered valid V31 external address; verify exact signature, txid, mempool acceptance, peer propagation, and recipient balance/history update.
2. Send ETH to an unregistered valid Ethereum address; verify chain ID, nonce, gas, signature recovery, broadcast, and receipt status.
3. Send BNB/BEP-20 on BSC to an unregistered valid BSC address; verify chain ID 56, contract address, token decimals, gas, broadcast, and receipt.
4. Paste an address shared by multiple EVM networks; verify the wallet asks for network selection and never guesses.
5. Paste a syntactically valid address for an unsupported network; verify clear unsupported-network response and no signing/broadcast.
6. Verify invalid checksum/format, insufficient funds, stale nonce/UTXO, fee failure, RPC mismatch, and user cancellation produce no broadcast.
7. Verify no recipient registration or ownership proof is requested in all supported-network send tests.