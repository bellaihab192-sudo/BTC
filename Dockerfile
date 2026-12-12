FROM golang:1.22-alpine AS build
RUN apk add --no-cache unzip findutils
COPY bitcoin_btc_v29_final_launch_gate.zip /tmp/btc-source.zip
RUN unzip -q /tmp/btc-source.zip -d /tmp/source \
 && ROOT="$(dirname "$(find /tmp/source -name go.mod -print -quit)")" \
 && test -n "$ROOT" \
 && test -f "$ROOT/cmd/node/main.go" \
 && mv "$ROOT" /buildsrc
WORKDIR /buildsrc
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out-btc-node ./cmd/node

FROM alpine:3.20
RUN apk add --no-cache su-exec socat
RUN addgroup -S btc && adduser -S -G btc btc
RUN mkdir -p /var/lib/btc && chown btc:btc /var/lib/btc
COPY --from=build /out-btc-node /usr/local/bin/btc-node
WORKDIR /var/lib/btc
EXPOSE 18338 8081
ENTRYPOINT ["/bin/sh","-c","chown btc:btc /var/lib/btc; socat TCP-LISTEN:18338,bind=0.0.0.0,reuseaddr,fork TCP:127.0.0.1:8338 & exec su-exec btc /usr/local/bin/btc-node"]
