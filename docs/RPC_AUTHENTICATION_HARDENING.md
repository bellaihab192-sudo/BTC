# RPC authentication hardening audit

Date: 2026-12-15

## Findings addressed

The previous RPC middleware had a duplicated exception that unintentionally let unauthenticated callers reach `POST /api/v1/bitcoin/mainnet/broadcast`. The browser wallet also expected the broadcast button to be enabled whenever the upstream Bitcoin node reported mainnet and completed initial block download, despite that route being an operator-level action.

## Implemented controls

- A single `authenticatedRPCHandler` now owns route access policy.
- Public website pages and explicitly read-only explorer/wallet APIs remain accessible without exposing the operator token to browser JavaScript.
- Native-chain `POST /tx` remains public because wallet users must be able to submit signed transactions to a public node. Its JSON body is capped at 1 MiB, unknown JSON fields are rejected, and trailing JSON values are rejected before consensus transaction validation.
- Bitcoin Mainnet raw-transaction broadcast now requires the operator `RPC_AUTH_TOKEN`. It is not exposed as an unauthenticated public relay.
- Mining start/stop, peer synchronization, and unlisted/admin routes require the operator token.
- Only `GET /health` and `GET /api/v1/bitcoin/mainnet/status` are explicitly public from the health/Bitcoin gateway group.
- The wallet UI now reports external Bitcoin broadcast as locked instead of claiming that it is available to an unauthenticated browser.

## Automated verification

`cmd/node/rpc_auth_test.go` covers:
- public website and wallet read paths;
- public read-only Bitcoin status;
- public signed native-chain transaction submission;
- authenticated Bitcoin Mainnet broadcast;
- authenticated mining and peer operations;
- rejection of unknown routes and invalid tokens.

The source inspection workflow on commit `99c6998c3899ea17ffa78c14f53156dc2f800c9c` ran `go test ./...` successfully, including `cmd/node`, and built the node binary successfully. The source guard was then refreshed for the final source tree digest.

## Remaining security work

- This is route-level shared-token protection, not a full API gateway. Add production-grade rate limiting, request quotas, abuse monitoring, and independent penetration review before exposing external Bitcoin broadcast.
- `RPC_AUTH_TOKEN` must be stored only as a Railway secret and never placed in website assets, client-side code, logs, or public configuration.
- Public read-only Bitcoin status still performs an upstream query; add bounded caching/backoff before using a provider with strict request quotas.
- Do not deploy until the Railway runtime configuration and network exposure have been reviewed.

## Safety status

No Railway deployment, environment-variable change, Genesis change, balance change, mining activation, trading activation, or withdrawal activation was performed. The Bitcoin Mainnet broadcast UI is intentionally disabled until a reviewed public-relay policy exists.
