FROM golang:1.22-alpine AS build
WORKDIR /src
COPY node/ ./
RUN set -eux; \
    test -f go.mod; \
    test -f cmd/node/main.go; \
    test -f cmd/node/web/index.html; \
    test -f cmd/node/web/swap.html; \
    test -f cmd/node/web/wallet.html; \
    go mod tidy; \
    go test ./cmd/node ./internal/...; \
    go vet ./cmd/node ./internal/...; \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out-btc-node ./cmd/node

FROM alpine:3.20
RUN apk add --no-cache su-exec socat
RUN addgroup -S btc && adduser -S -G btc btc
RUN mkdir -p /var/lib/btc && chown btc:btc /var/lib/btc
COPY --from=build /out-btc-node /usr/local/bin/btc-node
WORKDIR /var/lib/btc
EXPOSE 18338 8081
ENTRYPOINT ["/bin/sh","-c","chown btc:btc /var/lib/btc; socat TCP-LISTEN:18338,bind=0.0.0.0,reuseaddr,fork TCP:127.0.0.1:8338 & exec su-exec btc /usr/local/bin/btc-node -rpc 0.0.0.0:8081"]
