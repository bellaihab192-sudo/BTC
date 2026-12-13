FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN go mod download && go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /observer .

FROM alpine:3.20
RUN addgroup -S observer && adduser -S -G observer observer \
    && mkdir -p /data && chown observer:observer /data
COPY --from=build /observer /usr/local/bin/observer
EXPOSE 8080
USER observer
ENTRYPOINT ["/usr/local/bin/observer"]
