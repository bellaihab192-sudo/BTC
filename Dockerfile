FROM golang:1.22-alpine AS build
RUN apk add --no-cache unzip findutils python3
COPY bitcoin_btc_v29_final_launch_gate.zip /tmp/btc-source.zip
COPY wallet.html /tmp/wallet.html
COPY swap.html /tmp/swap.html
COPY index.html /tmp/index.html
COPY .github/scripts/patch_official_site.py /tmp/patch_official_site.py
COPY .github/scripts/patch_auto_mining.py /tmp/patch_auto_mining.py
COPY p2p-v31/p2p.go /tmp/p2p-v31.go
COPY p2p-v31/p2p_test.go /tmp/p2p-v31_test.go
RUN unzip -q /tmp/btc-source.zip -d /tmp/source \
 && ROOT="$(dirname "$(find /tmp/source -name go.mod -print -quit)")" \
 && test -n "$ROOT" \
 && test -f "$ROOT/cmd/node/main.go" \
 && mkdir -p "$ROOT/cmd/node/web" \
 && cp /tmp/wallet.html "$ROOT/cmd/node/web/wallet.html" \
 && cp /tmp/swap.html "$ROOT/cmd/node/web/swap.html" \
 && cp /tmp/index.html "$ROOT/cmd/node/web/index.html" \
 && python3 /tmp/patch_official_site.py "$ROOT/cmd/node/main.go" \
 && python3 /tmp/patch_auto_mining.py "$ROOT" \
 && mkdir -p "$ROOT/internal/p2p" \
 && rm -f "$ROOT/internal/p2p/"*.go \
 && cp /tmp/p2p-v31.go "$ROOT/internal/p2p/p2p.go" \
 && cp /tmp/p2p-v31_test.go "$ROOT/internal/p2p/p2p_test.go" \
 && mv "$ROOT" /buildsrc
WORKDIR /buildsrc
RUN go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out-btc-node ./cmd/node

FROM alpine:3.20
RUN apk add --no-cache su-exec socat
RUN addgroup -S btc && adduser -S -G btc btc
RUN mkdir -p /var/lib/btc && chown btc:btc /var/lib/btc
COPY --from=build /out-btc-node /usr/local/bin/btc-node
WORKDIR /var/lib/btc
EXPOSE 18338 8081
ENTRYPOINT ["/bin/sh","-c","chown btc:btc /var/lib/btc; socat TCP-LISTEN:18338,bind=0.0.0.0,reuseaddr,fork TCP:127.0.0.1:8338 & exec su-exec btc /usr/local/bin/btc-node -rpc 0.0.0.0:8081"]
