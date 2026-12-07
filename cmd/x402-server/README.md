# x402-server

dbEngine code generation as a paid HTTP API: `POST /v1/generate` takes SQL `CREATE TABLE`
statements and returns C# (Dapper), Rust (sqlx), Kotlin (Exposed) or C++ (SOCI) code. Each call
is paid in USDC with [x402](https://www.x402.org).

```sh
X402_FREE=1 go run .                                   # local, no payments
X402_PAY_TO=0xYourWallet go run .                      # Base Sepolia testnet
docker build -f Dockerfile -t dbengine-codegen ../..                 # image (context: repo root)
```

Configuration, deployment and marketplace listing: [docs/x402-service.md](../../docs/x402-service.md).

This folder is a separate Go module, so its x402 dependencies are not pulled into the dbEngine
library.
