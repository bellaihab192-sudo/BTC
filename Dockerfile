FROM golang:1.22-alpine AS build
WORKDIR /src
RUN apk add --no-cache unzip findutils python3
COPY bitcoin_btc_v29_final_launch_gate.zip /tmp/btc-source.zip
COPY wallet.html /tmp/wallet.html
COPY swap.html /tmp/swap.html
COPY index.html /tmp/index.html
COPY .github/scripts/patch_official_site.py /tmp/patch_official_site.py
COPY .github/scripts/patch_canonical_amm_quote.py /tmp/patch_canonical_amm_quote.py
COPY .github/scripts/patch_v31_wallet_relay.py /tmp/patch_v31_wallet_relay.py
COPY .github/scripts/patch_bitcoin_mainnet_rpc.py /tmp/btc-repo/.github/scripts/patch_bitcoin_mainnet_rpc.py
COPY .github/scripts/verify_bitcoin_mainnet_rpc_auth.py /tmp/verify_bitcoin_mainnet_rpc_auth.py
COPY internal/bitcoinrpc/client.go /tmp/btc-repo/internal/bitcoinrpc/client.go
COPY internal/bitcoinrpc/client_test.go /tmp/btc-repo/internal/bitcoinrpc/client_test.go
COPY p2p-v31/p2p.go /tmp/p2p-v31.go
COPY p2p-v31/p2p_test.go /tmp/p2p-v31_test.go
COPY p2p-v31/p2p_integration_test.go /tmp/p2p-v31_integration_test.go
COPY tools/node-http-e2e/node_http_e2e_test.go /tmp/node_http_e2e_test.go
COPY bridge-observer-sync/observer_sync.go /tmp/observer_sync.go
COPY bridge-observer-sync/observer_sync_test.go /tmp/observer_sync_test.go
COPY .github/scripts/patch_gross_chain_observer.py /tmp/patch_gross_chain_observer.py
COPY .github/scripts/apply_evm_block_commitment.py .github/scripts/apply_evm_block_commitment.py
COPY .github/scripts/apply_evm_runtime.py .github/scripts/apply_evm_runtime.py
COPY .github/scripts/apply_evm_consensus_guard.py .github/scripts/apply_evm_consensus_guard.py
COPY .github/scripts/apply_evm_consensus_transition.py .github/scripts/apply_evm_consensus_transition.py
COPY .github/scripts/apply_evm_store_recovery_test.py .github/scripts/apply_evm_store_recovery_test.py
COPY .github/scripts/apply_evm_replay_hooks.py .github/scripts/apply_evm_replay_hooks.py
COPY .github/scripts/apply_candidate_block.py .github/scripts/apply_candidate_block.py
COPY internal/core/candidate_block.go internal/core/candidate_block.go
COPY internal/core/candidate_block_test.go internal/core/candidate_block_test.go
COPY tools/evm-execution-prototype/ tools/evm-execution-prototype/
COPY tools/node-store-tests/store_load_evm_guard_test.go tools/node-store-tests/store_load_evm_guard_test.go
RUN unzip -q /tmp/btc-source.zip -d /tmp/source \
 && ROOT="$(dirname "$(find /tmp/source -name go.mod -print -quit)")" \
 && test -n "$ROOT" \
 && test -f "$ROOT/cmd/node/main.go" \
 && cp /tmp/observer_sync.go "$ROOT/internal/bridgejournal/observer_sync.go" \
 && cp /tmp/observer_sync_test.go "$ROOT/internal/bridgejournal/observer_sync_test.go" \
 && python3 /tmp/patch_gross_chain_observer.py "$ROOT/cmd/node/main.go" "$ROOT/internal/bridgejournal/journal.go" \
 && mkdir -p "$ROOT/cmd/node/web" \
 && cp /tmp/wallet.html "$ROOT/cmd/node/web/wallet.html" \
 && cp /tmp/swap.html "$ROOT/cmd/node/web/swap.html" \
 && cp /tmp/index.html "$ROOT/cmd/node/web/index.html" \
 && python3 /tmp/patch_official_site.py "$ROOT/cmd/node/main.go" \
 && python3 /tmp/patch_canonical_amm_quote.py "$ROOT/cmd/node/main.go" \
 && python3 /tmp/patch_v31_wallet_relay.py "$ROOT/cmd/node/main.go" \
 && python3 /tmp/btc-repo/.github/scripts/patch_bitcoin_mainnet_rpc.py "$ROOT" \
 && python3 /tmp/verify_bitcoin_mainnet_rpc_auth.py "$ROOT/cmd/node/main.go" \
 && mkdir -p "$ROOT/internal/p2p" \
 && rm -f "$ROOT/internal/p2p/"*.go \
 && cp /tmp/p2p-v31.go "$ROOT/internal/p2p/p2p.go" \
 && cp /tmp/p2p-v31_test.go "$ROOT/internal/p2p/p2p_test.go" \
 && cp /tmp/p2p-v31_integration_test.go "$ROOT/internal/p2p/p2p_integration_test.go" \
 && python3 .github/scripts/apply_evm_block_commitment.py "$ROOT" \
 && python3 .github/scripts/apply_evm_runtime.py "$ROOT" \
 && python3 .github/scripts/apply_evm_consensus_guard.py "$ROOT" \
 && python3 .github/scripts/apply_candidate_block.py "$ROOT" \
 && python3 .github/scripts/apply_evm_consensus_transition.py "$ROOT" \
 && python3 .github/scripts/apply_evm_store_recovery_test.py "$ROOT" \
 && python3 .github/scripts/apply_evm_replay_hooks.py "$ROOT" \
 && mkdir -p "$ROOT/tools/node-http-e2e" \
 && cp /tmp/node_http_e2e_test.go "$ROOT/tools/node-http-e2e/node_http_e2e_test.go" \
 && mv "$ROOT" /buildsrc
WORKDIR /buildsrc
RUN go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out-btc-node ./cmd/node

# Export target: this is the exact post-overlay source tree used by the
# successful tests and binary compilation above, not the pre-overlay ZIP.
FROM scratch AS materialized-source
COPY --from=build /buildsrc/ /

FROM alpine:3.20
RUN apk add --no-cache su-exec socat
RUN addgroup -S btc && adduser -S -G btc btc
RUN mkdir -p /var/lib/btc && chown btc:btc /var/lib/btc
COPY --from=build /out-btc-node /usr/local/bin/btc-node
WORKDIR /var/lib/btc
EXPOSE 18338 8081
ENTRYPOINT ["/bin/sh","-c","chown btc:btc /var/lib/btc; socat TCP-LISTEN:18338,bind=0.0.0.0,reuseaddr,fork TCP:127.0.0.1:8338 & exec su-exec btc /usr/local/bin/btc-node -rpc 0.0.0.0:8081"]
