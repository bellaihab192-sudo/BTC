# Official Wallet Staking Requirements V1

Status: implementation specification; no staking transaction is enabled by this document.

## Product scope

The official wallet must provide one Staking area for every asset explicitly listed in the platform's signed official-asset registry. The initial network adapters to evaluate are:

- Bitcoin Mainnet native BTC (V31)
- Ethereum Mainnet ETH
- BNB Smart Chain native BNB
- Officially approved tokens only when their issuer, contract address, network, and staking program have been verified and added to the registry.

Never infer that every token on a supported network is an official asset. Never show an asset as stakeable solely because it has a balance.

## Chain-specific safety requirements

### Bitcoin Mainnet BTC (V31)

V31 is a SHA-256 proof-of-work chain. Proof-of-work mining is not proof-of-stake. A native BTC staking feature must remain unavailable until the protocol owners deploy and audit a specific staking mechanism (for example, an explicit on-chain escrow/locking protocol with enforceable withdrawal rules) and publish its consensus, custody, reward, slashing, and recovery semantics. Do not label mining as staking, and do not promise yield from the 5,000,000 BTC reserve.

### Ethereum Mainnet ETH

Enable only through a verified, explicitly selected staking route. Distinguish native validator staking from third-party pooled or liquid staking. Show minimums, validator/operator, lock and exit/withdrawal periods, queue status, fees, slashing/penalty risks, and the exact contract or protocol. Never imply that a liquid staking token is native ETH.

### BNB Smart Chain BNB

Enable only through verified official staking/delegation contracts and a confirmed network/contract allowlist. Show validator selection, unbonding period, reward calculation, commission, and contract addresses. Verify chain ID 56 and transaction simulation before user approval.

## Required wallet behavior

- Read-only discovery first; show only verified programs and their current chain-derived terms.
- Separate available, locked, pending-unbonding, and claimable-reward balances.
- Show reward history with transaction hashes and source block/epoch.
- Present estimated APR/APY only when sourced from the protocol, with timestamp and clear variable-rate disclosure. Never hardcode guaranteed returns.
- Before signing, show network, asset, amount, destination/contract, fees, lock duration, withdrawal conditions, and risks.
- Require explicit per-transaction confirmation; support cancellation only where the underlying protocol permits it.
- Provide unstake/withdraw and claim-reward flows with state tracking and confirmation monitoring.
- Protect against wrong-chain signing, malicious token approvals, unlimited allowances, replay, stale quotes, and duplicate submissions.
- Never request or transmit a seed phrase/private key. Keep signing local and use the audited platform transaction signer.
- Do not count staked funds as spendable wallet balance or double-count reserve liquidity.

## Backend and audit requirements

Each chain adapter must implement typed read, quote/simulate, stake, unstake, claim, and transaction-status interfaces. Write operations remain disabled until the adapter has:
- audited protocol/contract references and immutable network identifiers;
- deterministic transaction construction and golden-vector tests;
- fork/test-environment integration tests, followed by controlled Mainnet verification;
- independent security review and documented incident/recovery procedures;
- verified reward accounting and reconciliation against chain events.

## Release gates

A Staking screen may be shown as "in development" while these gates are incomplete. It must not show active deposit/unstake controls, fabricated rates, balances, or rewards. Enable each asset independently only after its own adapter passes all gates. iOS and Android must use the same protocol definitions and shared transaction vectors, with platform-specific secure signing/storage.
