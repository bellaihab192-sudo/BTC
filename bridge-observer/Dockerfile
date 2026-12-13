FROM golang:1.22-alpine AS build
WORKDIR /src
COPY main.go .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /observer .

FROM alpine:3.20
RUN addgroup -S observer && adduser -S -G observer observer
COPY --from=build /observer /usr/local/bin/observer
USER observer
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/observer"]
