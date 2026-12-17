# BTC Swap Website — current implementation

The node serves `cmd/node/web/swap.html` at `/swap`. The UI is Arabic/RTL and identifies the native BTC asset. It lists BTC, ETH, USDT, USDC, BNB, SOL and XRP, but clearly marks external assets as unavailable.

## API

- `GET /api/v1/swap/assets`: returns the native asset, informational external-asset catalog, executable market list, and status.
- `GET /api/v1/swap/quote?from=BTC&to=ETH`: validates the pair parameters and returns `503 no_executable_route` until a consensus-verified adapter and funded market exist.

## Why external swaps are not active

The chain's current UTXO type represents only native BTC. A real cross-chain swap needs chain-specific proof verification and custody/atomic-swap logic, plus a funded quote side. Merely listing ETH/USDT/etc. or displaying a price would be misleading. The UI therefore disables those pairs and quote endpoint refuses to fabricate quotes. The swap execution endpoint is deliberately not exposed yet.

## Local test

```sh
go test ./...
go vet ./...
go build ./cmd/node
go run ./cmd/node -data ./data -listen 127.0.0.1:8338 -rpc 127.0.0.1:8081
# Open http://127.0.0.1:8081/swap
```

This is a development preview, not a deployed public website or production exchange.
