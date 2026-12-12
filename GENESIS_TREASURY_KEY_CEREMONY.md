# Genesis treasury key ceremony

Status: REQUIRED OPERATOR ACTION — NO TREASURY ADDRESS HAS BEEN GENERATED OR FUNDED.

## Security requirements

1. Generate the treasury keypair on an offline, trusted machine using the wallet implementation built from the exact release commit.
2. Keep the private key and recovery material offline under operator custody. Never paste them into ChatGPT, GitHub, Railway variables, logs, or support tickets.
3. Derive the public key and address using the exact mainnet network parameters and address prefix from the release candidate. Do not reuse a testnet address.
4. Verify the derived address independently with a second build or independent implementation.
5. Submit only the public address and public key for review. Do not submit signing secrets.
6. Reproducibly build the genesis block with the 5,000,000 BTC allocation, then verify the genesis hash and allocation on at least two independently operated nodes.
7. Publish the address as funded only after the canonical genesis output is present and independently verified.

## Launch gate

The network must remain a candidate until the runtime source, manifest, wallet parameters, consensus tests, genesis allocation, node identity, RPC security, persistence, and peer synchronization all agree. Do not expose the current unauthenticated mutation RPC or treat the existing candidate services as mainnet.

The reduced initial subsidy is 38.09532887 BTC, halving every 210,000 blocks. The implementation must enforce the global 21,000,000 BTC ceiling including the 5,000,000 BTC genesis allocation.
