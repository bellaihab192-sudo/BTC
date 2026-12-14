FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY observer/main.go ./main.go
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /observer .
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /observer /observer
EXPOSE 8090
ENTRYPOINT ["/observer"]
