# Bitcoin Mainnet broadcast gateway (QuickNode)

This gateway is deliberately separate from the native asset of this chain.

## What it does
- Reads Bitcoin node identity and synchronization state with `getblockchaininfo`.
- Accepts a raw Bitcoin transaction that has already been signed by an external Bitcoin wallet.
- Broadcasts it with `sendrawtransaction` only when the endpoint reports `chain=main` and is not in initial block download.
- Never receives private keys, constructs a Bitcoin wallet, signs transactions, or converts native-chain BTC into Bitcoin BTC.

## Railway configuration
Set `BITCOIN_RPC_URL` and `BITCOIN_RPC_TOKEN` on the BTC Mainnet node service using the existing QuickNode Mainnet endpoint and its `x-token` credential. The gateway also accepts `QUICKNODE_BITCOIN_RPC_URL` and `QUICKNODE_BITCOIN_RPC_TOKEN` as aliases. Keep both values in Railway variables only; never commit them to Git or place them in browser code.

## API
- `GET /api/v1/bitcoin/mainnet/status`: reports configured state, Bitcoin chain, block height and whether broadcasting is enabled.
- `POST /api/v1/bitcoin/mainnet/broadcast`: JSON body `{"raw_tx_hex":"<externally-signed-raw-transaction>"}`; returns the Bitcoin transaction ID after QuickNode accepts it.

The node's existing RPC authentication middleware protects these routes when `RPC_AUTH_TOKEN` is configured. The QuickNode upstream request uses the `x-token` header when `BITCOIN_RPC_TOKEN` is set. The browser wallet includes a separate panel for checking QuickNode and broadcasting a signed raw transaction.

## Important asset distinction
The regular wallet send function spends the native `btc:native` UTXOs on `btc-mainnet-v10` and pays addresses with this chain's `btc` prefix. The QuickNode gateway broadcasts actual Bitcoin Mainnet transactions funded and signed by a Bitcoin wallet. This gateway does not bridge, wrap, lock, mint, burn, or debit the native asset. A native-asset-to-Bitcoin bridge still requires audited custody/locking, proof verification, replay protection and independently funded BTC reserves.
