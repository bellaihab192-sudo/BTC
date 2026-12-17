FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/btc-node ./cmd/node

FROM alpine:3.20
RUN addgroup -S btc && adduser -S -G btc btc
WORKDIR /app
COPY --from=build /out/btc-node /usr/local/bin/btc-node
RUN mkdir -p /var/lib/btc && chown -R btc:btc /var/lib/btc
USER btc
EXPOSE 8338 8081
ENTRYPOINT ["/usr/local/bin/btc-node"]
