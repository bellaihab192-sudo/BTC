# EVM BTC Asset Identity and Contract-Address Policy

- Status: Proposed; not implemented or activated
- Applies to: Bitcoin Mainnet V31 parallel EVM domain
- Production actions: none

## The three identities must not be conflated

### 1. Native BTC on the UTXO domain

- Asset identifier: `btc:native`
- Address format: `btc...`
- Ownership: native UTXO spend conditions and the existing Ed25519 signature rules.
- Contract address: none. A native UTXO asset is not an EVM smart contract.

### 2. Native gas currency on the EVM domain

An EVM execution domain can designate BTC as its native gas currency. In that case:

- EVM account addresses are `0x...`.
- Balances are held in the EVM account-state trie.
- Gas is paid in the EVM domain's native BTC denomination.
- There is no ERC-20 contract address for the native gas currency.
- The EVM ledger must be committed to consensus and must have explicit issuance, transfer, fee, and accounting rules.

This is the cleanest model if the intended outcome is that users have BTC balances at EVM `0x...` addresses on this chain. However, these EVM balances are a separate execution-domain ledger until a consensus-defined atomic conversion mechanism is implemented. They must not be advertised as freely spendable UTXO BTC without that mechanism.

### 3. ERC-20 representation of BTC

An ERC-20 contract address beginning with `0x...` is created only after deploying a token contract on the activated EVM chain.

The ERC-20 representation is a token ledger, not automatically the same as the native UTXO asset. Before any minting or transfer is enabled, the protocol must choose and enforce one of these models:

- **Lock-and-mint:** lock native UTXO BTC under a verifiable custody/bridge script or threshold custody arrangement, then mint the same quantity of ERC-20 units. Burn on redemption, release only after canonical burn proof and replay protection.
- **Burn-and-mint:** burn native units under consensus rules and mint EVM units under the same atomic state transition. This requires a native consensus upgrade and deterministic cross-domain execution.
- **Independent EVM issuance:** create a separate EVM asset with a clearly distinct identity. It must not be marketed as fully backed native BTC.

No ERC-20 minting may occur solely because a wallet address was entered or a website balance was displayed.

## Required invariants

1. Total redeemable supply must never exceed provably locked or burned native BTC.
2. Every lock, mint, burn, and release must have a unique cross-domain operation ID and replay protection.
3. Finality and reorganization rules must prevent minting against orphaned native-chain deposits.
4. EVM account state and native UTXO state must update atomically or through a formally specified finality protocol.
5. The same unit denomination and decimal conversion must be explicit; do not assume ERC-20 decimals equal native smallest-unit precision.
6. Explorer and wallet UIs must label the asset domain and backing status accurately.
7. A contract address must not be fabricated or displayed until a deployment transaction is included in a canonical EVM block and its bytecode/code hash is independently verified.

## Address and Binance Web3 compatibility

A `0x...` destination is valid only for the EVM account domain. It must never be converted into a native UTXO output by stripping or changing characters.

Wallet discovery and token import are separate from network registration. A wallet may support an EVM chain's native gas currency without an ERC-20 contract address, while an ERC-20 token import requires the deployed contract address and correct chain ID.

## Release gates

- EVM execution and account state are consensus-integrated and persistent.
- Native BTC issuance and EVM BTC accounting reconcile under the selected conversion model.
- Two nodes agree on EVM balances, token storage, receipts, and cross-domain operations.
- Reorg and restart tests prove no duplicate mint, release, or spend.
- Contract bytecode and address are verified on the canonical chain.
- Deposits, withdrawals, swaps, and bridge routes remain disabled until independent end-to-end tests and operator approval pass.
