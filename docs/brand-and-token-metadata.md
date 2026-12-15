# Bitcoin Mainnet brand and token metadata

## Approved brand asset

The project owner explicitly approved the supplied orange circular mark with a white Bitcoin symbol for:
- the Bitcoin Mainnet network identity;
- the native BTC asset identity; and
- the default logo for EVM-issued assets, unless a token-specific logo is separately approved.

The scalable SVG at `assets/brand/bitcoin-mainnet.svg` is a traced vector rendition of the supplied image. The original uploaded PNG is the visual source of truth.

Original uploaded PNG SHA-256: `7d7bf051620df6b47df7d931ace90c2c28782d5a123d7faa9480770e359f26da`

Traced SVG SHA-256: `cc195e060d1df2b6eccbdcc0cb388eea6c4898b9f5c0c66d20b6b58335bb4fcd`

## Identity and logo rules

1. Network identity and native BTC asset identity may share this approved logo, but they remain separate metadata records.
2. Native BTC is the chain-native asset. It does not acquire an EVM contract address merely because an EVM execution layer is added.
3. Every EVM token is a separate asset identified by `(chainId, contractAddress)`. Its metadata must include its own name, symbol, decimals, logo URI, and SHA-256 fingerprint of the logo file.
4. The approved mark is the default EVM-token logo when no token-specific logo is supplied and approved. Sharing the logo does not make an EVM token native BTC.
5. A token-specific logo, when approved, replaces the default logo only for that token's metadata record; it must not overwrite the network or native BTC logo.
6. External wallets and exchanges display logos only after they accept and verify the relevant network/token metadata. A repository change cannot guarantee third-party listing or display.
7. Do not publish an EVM token listing until its Chain ID and deployed contract address are known and verified. Never invent either value.

## Publication metadata

Recommended network metadata fields: `name`, `nativeCurrency`, `rpcUrls`, `chainId`, `explorers`, and `icon`/logo reference.

Recommended EVM token metadata fields are enforced by `schemas/evm-token-metadata.schema.json`: `name`, `symbol`, `chainId`, `contractAddress`, `decimals`, `logoURI`, `logoSha256`, and `assetType`.

## Implementation boundary

This PR adds a static brand asset and metadata policy/schema only. It does not select an EVM Chain ID, deploy contracts, alter consensus, issue tokens, modify balances/reserves, enable swaps or withdrawals, or deploy to Railway.
