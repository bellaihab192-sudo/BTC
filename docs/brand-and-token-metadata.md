# Bitcoin Mainnet brand and token metadata

## Approved brand asset

The project owner approved the supplied orange circular mark with a white Bitcoin symbol as the logo for:
- the Bitcoin Mainnet network identity;
- the native BTC asset identity; and
- the default logo for EVM-issued assets created through the project's EVM layer, unless a token-specific logo is explicitly approved.

The SVG in `assets/brand/bitcoin-mainnet.svg` is a scalable web rendition of the approved mark. The uploaded source was detected as WebP data despite its `.png` filename.

Source upload SHA-256: `c16d3b84acfce05678568fe412bb82a02767cd91bf9fc151ce3478c3e005cce0`

Normalized PNG rendition SHA-256 (for audit/reference): `7d7bf051620df6b47df7d931ace90c2c28782d5a123d7faa9480770e359f26da`

SVG rendition SHA-256: `25d7ea3e78d79c037c9938be79e69a1e1d1ebe95f05f31404d2c4b0c1d0852f1`

## Identity rules

1. Network branding and native BTC branding may use the approved logo, but they remain separate metadata records.
2. Native BTC is the chain's native asset. It does not acquire an EVM contract address merely because an EVM execution layer is added.
3. Every EVM token is a distinct asset identified by the tuple `(chainId, contractAddress)`. Its metadata must carry its own name, symbol, decimals, logo URI, and SHA-256 logo fingerprint.
4. The approved Bitcoin Mainnet logo is the default EVM-token logo at creation time when no separately approved token logo is supplied. This does not make that token native BTC.
5. Wallets and external listings may display the logo only where their metadata/listing systems accept and verify the asset record. Repository inclusion alone does not guarantee that an external platform has listed the network or displays its logo.
6. Do not publish an EVM token record until its chain ID is formally selected and the deployed contract address is known. Do not invent either value.

## Current implementation boundary

This change adds brand assets and a metadata schema/policy only. It does not choose an EVM Chain ID, deploy contracts, alter consensus, issue tokens, modify balances, enable swaps/withdrawals, or deploy to Railway.
