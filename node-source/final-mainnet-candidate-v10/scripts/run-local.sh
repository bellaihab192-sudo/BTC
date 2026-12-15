#!/bin/sh
set -eu
go test ./...
go run ./cmd/node -data ./data -listen 127.0.0.1:8338 -rpc 127.0.0.1:8081
