# BTC Mainnet Preflight — blockers and acceptance criteria

Status: **NO-GO for public mainnet deployment**. This document is a non-invasive preflight record. It does not change consensus, genesis, chain data, Railway services, or reserve balances.

## 1. Repository/build integrity

The current `main` tree (commit `1ccf836a2d0d44400c5b38cb9f04073363824754`) contains root-level Go files including `main.go`, `types.go`, and `store.go`, but does not contain the imported directories `internal/amm`, `internal/core`, `internal/market`, `internal/p2p`, `internal/store`, or `internal/wallet`.

At the same time:
- `main.go` imports those `bitcoin-core-v3/internal/...` packages and embeds `web/swap.html` and `web/wallet.html`.
- `types.go` declares `package core` at repository root.
- `store.go` declares `package store` at repository root and imports `bitcoin-core-v3/internal/core`.
- The recursive Git tree on this commit has no `internal/` or `web/` directories.

Therefore the checked-in tree is structurally inconsistent with the imports/embed directives. Do not treat this source snapshot as a verified deployable Go build. Restore the complete, matching source tree or refactor it coherently, then run `gofmt`, `go test ./...`, and `go build ./...` in CI before any node deployment.

## 2. Supply and reserve consensus decision

The current constants define:
- Maximum supply: 21,000,000 BTC (2,100,000,000,000,000 satoshis).
- Initial block reward: 50 BTC.
- Halving interval: 210,000 blocks.

The requested official reserve specification is 21,000,000 BTC. Allocating all 21 million BTC at genesis consumes the entire hard supply cap. It cannot coexist with additional positive mining subsidies without exceeding the cap.

Before genesis is implemented, the protocol must explicitly choose and test one mutually consistent policy:
1. **Full-supply reserve:** allocate 21 million BTC to the official reserve at genesis and set block subsidy to zero from genesis onward (miners may receive transaction fees, subject to consensus rules); or
2. **Reserve plus mining issuance:** reserve less than 21 million BTC and publish the exact reserve amount and issuance schedule so the combined total never exceeds the cap.

Do not silently mint beyond the cap, reduce the reserve, or change the reward schedule. Any policy change requires an explicit protocol decision and a new, deterministic genesis specification.

The requested reference valuation of 64,000 USD per BTC is not a consensus fact and must not be represented as a market price without a live, independently verifiable market/oracle source.

## 3. Genesis reserve proof requirements

A reserve is real on-chain only after all of the following are independently reproducible:
- The genesis transaction/output (or a later confirmed funding transaction) creates the exact reserve UTXO amount and native asset ID.
- The reserve output is locked to a published, controlled BTC address and has an auditable ownership/custody policy.
- The genesis hash and allocation are deterministic and reproduced by independent nodes.
- The explorer and reserve API derive balances from the canonical UTXO set, with spent/unspent status and block inclusion proof.
- Tests prove that ordinary transactions cannot spend locked reserve outputs and that only the authorized reserve policy can move them.
- No private key, seed phrase, or signing secret is committed to GitHub or sent through chat.

A reserve label or pool registration record alone is not proof of funds.

## 4. Public network and API security

The currently inspected Railway node deployment log showed P2P and RPC listeners bound to `0.0.0.0`. The source has state-changing HTTP endpoints for transaction submission and mining, and the launch notes identify RPC authentication/hardening as incomplete.

Before exposing the node:
- Keep administrative/state-changing RPC private; do not publish it directly.
- Add authenticated, rate-limited public APIs and strict method/body limits.
- Restrict P2P ingress/egress and validate peer protocol, resource limits, and abuse handling.
- Verify TLS termination, secrets handling, backups, restore drills, and persistent-volume behavior.
- Run security and consensus reviews on a separate environment.

Do not change the existing testnet listener or persistent volume as part of this preflight document.

## 5. Trading and cross-chain readiness

A real executable market requires two-sided funded assets, canonical reserve UTXOs, correct swap execution and settlement, fee/LP accounting, slippage and failure handling, and independent tests. Cross-chain swaps additionally require audited chain-specific verification/bridge custody and funded liquidity on each supported network.

The current node source explicitly reports external assets such as ETH, USDT, USDC, BNB, SOL, and XRP as unsupported because verified adapters and funded markets are not deployed. It returns no executable external markets. Do not display these pairs as live or accept deposits for them until their complete verification and settlement paths are deployed and audited.

## 6. Release gate

A public mainnet release remains blocked until:
- [ ] One complete source tree builds reproducibly in CI.
- [ ] All unit, integration, property, fuzz, and multi-node consensus tests pass.
- [ ] Genesis allocation, reserve custody, subsidy policy, and supply invariants are formally specified and independently reviewed.
- [ ] The final genesis hash is reproduced by independent operators.
- [ ] P2P/RPC security review and wallet/key-management audit pass.
- [ ] Persistent storage, backups, restore, reorg, and upgrade tests pass.
- [ ] Public explorer data is checked against independent node state.
- [ ] Each advertised swap market is funded and end-to-end tested; unsupported chains remain disabled.
- [ ] A separate production environment is provisioned and validated without touching the existing testnet.

**Safety rule:** keep the existing testnet chain and volume intact. Do not relabel the candidate chain as mainnet, replace its genesis, or migrate its data into a new network.
