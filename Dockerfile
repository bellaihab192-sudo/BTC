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
RUN apk add --no-cache su-exec
RUN addgroup -S btc && adduser -S -G btc btc
RUN mkdir -p /var/lib/btc && chown btc:btc /var/lib/btc
COPY --from=build /out-btc-node /usr/local/bin/btc-node
COPY docker/btc-entrypoint.sh /usr/local/bin/btc-entrypoint
RUN chmod 0755 /usr/local/bin/btc-entrypoint
WORKDIR /var/lib/btc
EXPOSE 8338 8081
ENTRYPOINT ["/usr/local/bin/btc-entrypoint"]
CMD ["-rpc", "0.0.0.0:8081"]
