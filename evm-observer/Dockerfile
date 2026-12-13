FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /evm-observer .

FROM alpine:3.20
RUN addgroup -S observer && adduser -S -G observer observer && mkdir -p /data && chown observer:observer /data
COPY --from=build /evm-observer /usr/local/bin/evm-observer
USER observer
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/evm-observer"]
