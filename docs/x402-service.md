# Paid code generation API (x402)

The dbEngine generators as a paid HTTP API. A client — usually an
AI agent — posts SQL `CREATE TABLE` statements, or a database design in DBML, Mermaid erDiagram,
Prisma or D2, and gets back models and data-access code for
C# (Dapper), Rust (sqlx), Kotlin (Exposed), C++ (SOCI) or Python (dataclasses + DB-API). No database is needed: the DDL
is
read by `schema.FromDDL`, which gives the same tables, types and keys as reading a live
PostgreSQL, MySQL, MariaDB, SQLite or Oracle database.

Every generation is paid per call in USDC with [x402](https://www.x402.org): the server answers
`402 Payment Required` with its price, the client signs a USDC authorization and repeats the
request, a facilitator verifies and settles it. There are no accounts or API keys for buyers.

Three pieces, so the API can run on its own or inside an existing server:

| Package                                                 | What it does                                                                                                                                                                   | Dependencies            |
|---------------------------------------------------------|--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|-------------------------|
| [`generators/codegenapi`](../generators/codegenapi)     | validates a request, reads the DDL, runs a generator, returns the files; JSON Schemas, examples, OpenAPI                                                                       | dbEngine only           |
| [`x402pay`](../x402pay)                                 | x402 payments for the generate route: `Paywall.Middleware()` for net/http, `Paywall.Wrap()` for fasthttp/httpgo handlers; configuration from the environment; CDP API key auth | x402 SDK, own Go module |
| [`x402pay/cmd/x402-server`](../x402pay/cmd/x402-server) | the standalone server and its Docker image                                                                                                                                     | both                    |

## Endpoints

| Method | Path            | Paid                              | What it does                                                                  |
|--------|-----------------|-----------------------------------|-------------------------------------------------------------------------------|
| `POST` | `/v1/generate`  | yes (`X402_PRICE`, default $0.01) | generated files as JSON (and the DDL of a design)                             |
| `POST` | `/v1/preview`   | no                                | tables, columns, types and keys read from the DDL; the DDL made from a design |
| `GET`  | `/`             | no                                | service description, price, network, wallet                                   |
| `GET`  | `/openapi.json` | no                                | OpenAPI 3.1 description                                                       |
| `GET`  | `/healthz`      | no                                | health check                                                                  |

Request (both POST endpoints; `language` and `package` only for `/v1/generate`):

```json
{
  "database": "postgres",
  "language": "csharp",
  "package": "Shop.Data",
  "ddl": "CREATE TABLE customers (id serial PRIMARY KEY, email varchar(120) NOT NULL UNIQUE, name text);"
}
```

- `database`: `postgres`, `mysql`, `mariadb`, `sqlite` or `oracle` — the dialect of the DDL and
  of the SQL in the generated code.
- `language`: `csharp`, `rust`, `kotlin`, `cpp`, `python` or `proto`. Rust has no Oracle (sqlx has no Oracle driver).
  `proto` returns a Go module: `.proto` files, buf setup and a server ([Protobuf API](protobuf.md)); it takes
  `transport` (`grpc`, the default, or `connect`) and `module` (the Go module path), and `package` is the protobuf package.
- `package`: C# namespace, Kotlin package or C++ namespace (dot separated identifiers); ignored
  for Rust. Defaults: `Generated.Data`, `generated.db`, `db`.
- `ddl`: `CREATE TABLE` statements, optionally with `CREATE UNIQUE INDEX`,
  `ALTER TABLE ... ADD PRIMARY KEY / UNIQUE`, `ALTER TABLE ... ALTER COLUMN ... ADD GENERATED ...
  AS IDENTITY / SET DEFAULT nextval(...)` and `COMMENT ON`. Output of `pg_dump -s`, `mysqldump
  --no-data` and `mariadb-dump --no-data` works as is. Views, functions and data are skipped.

Response:

```json
{
  "language": "csharp", "library": "Dapper", "database": "postgres", "package": "Shop.Data",
  "tables": ["customers"],
  "files": [{"path": "Customers.cs", "content": "..."}]
}
```

### A design instead of DDL

Send `design` (and optionally `format`) in place of `ddl`. The design is turned into the
`CREATE TABLE` statements of the database with [`generators/design`](design-import.md) — the
same as `design2ddl` — and the answer carries them as `ddl`, next to the files:

```json
{
  "language": "python",
  "format": "dbml",
  "design": "Project shop { database_type: 'PostgreSQL' }\nTable customers {\n  id int [pk, increment]\n  email varchar(120) [not null, unique]\n}\nTable orders {\n  id bigint [pk, increment]\n  customer_id int [not null, ref: > customers.id]\n}"
}
```

- `design`: DBML (dbdiagram.io), Mermaid `erDiagram` (a Markdown text with a ```` ```mermaid ````
  block works), Prisma schema or D2 `sql_table` shapes; at most `X402_MAX_DDL_BYTES`.
- `format`: `dbml`, `mermaid`, `prisma` or `d2`; found from the text when omitted.
- `database`: optional here. Without it, the database the design names (DBML `database_type`,
  Prisma `provider`), else `postgres`. With it, the same design gives MySQL, SQLite or Oracle DDL.
- Send `ddl` or `design`, not both. An invalid design answers `400` with the line of the error,
  and is not charged.

`/v1/preview` with a design is free: it answers the tables and the DDL, so an agent can check
what its design becomes before paying for the code.

A request that fails validation answers `400` with `{"error": "..."}` and **is not charged**:
the x402 middleware settles a payment only after a successful (2xx) answer.

## Run it locally

```sh
cd x402pay
X402_FREE=1 go run ./cmd/x402-server      # no payments: development only
curl -s localhost:8080/v1/generate -d '{"database":"sqlite","language":"rust",
  "ddl":"CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT NOT NULL)"}'
```

`x402pay` is its own Go module (`x402pay/go.mod`, with `replace` to the repository), so the
x402 and Ethereum dependencies never reach users of the dbEngine library.

## Inside your own server

The API can be mounted under any path of an existing site; gozaurus serves it from its gate as
`/api/codegen/...`. With net/http:

```go
cfg, err := x402pay.LoadConfig(os.Getenv)
pay, err := x402pay.New(cfg, "/api/codegen"+codegenapi.GeneratePath, nil)
err = pay.Initialize(ctx)                   // asks the facilitator what it supports
handler = pay.Middleware()(mux)             // mux serves the routes with codegenapi
```

With fasthttp handlers that return the answer, as httpgo's `apis.ApiRouteHandler` does:

```go
route.Fnc = pay.Wrap(generate)              // 402 without payment; settles after a < 400 answer
```

`Wrap` leaves writing the answer to the framework and puts the settlement into the
`PAYMENT-RESPONSE` header. The payment header of a request is about 4 KB, so a fasthttp server
needs `ReadBufferSize` above the default 4096 (16 KB is plenty).

The gozaurus gate does exactly this in its `codegen` package: the routes are
`/api/codegen/v1/generate` (paid), `/api/codegen/v1/preview`, `/api/codegen/` and
`/api/codegen/openapi.json`, configured by the same `X402_*` variables (`PUBLIC_URL` falls back
to `SITE_URL`) and switched off while `X402_PAY_TO` is not set. At the site root it also serves
`/openapi.json` (with `x-payment-info` on the paid operation) and `/.well-known/x402`, the two
documents x402scan and agentcash read to discover paid routes.

### Releasing for other modules

`x402pay` is a nested module, so it is tagged with its folder as prefix. Both tags go on the
same commit; `x402pay/go.mod` requires the dbEngine version of that commit:

```sh
git tag v1.2.34 && git tag x402pay/v0.1.1 && git push --tags
# in the module that uses it (gozaurus):
go get github.com/ruslanBik4/dbEngine@v1.2.34 github.com/ruslanBik4/dbEngine/x402pay@v0.1.1
```

## Configuration

| Variable                               | Default                                                                      | Meaning                                                                                       |
|----------------------------------------|------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------|
| `X402_PAY_TO`                          | — (required)                                                                 | `0x...` address of the wallet that receives USDC                                              |
| `X402_NETWORK`                         | `eip155:84532`                                                               | Base Sepolia (testnet); `eip155:8453` or `base` for Base mainnet                              |
| `X402_SOLANA_PAY_TO`                   | —                                                                            | base58 address of a Solana wallet: the route also takes USDC on Solana                        |
| `X402_SOLANA_NETWORK`                  | Solana mainnet with Base mainnet, else devnet                                | `solana`, `solana-devnet` or a `solana:...` CAIP-2 id                                         |
| `X402_SOLANA_RPC_URL`                  | —                                                                            | optional Solana RPC; adds a recent blockhash to the payment terms                             |
| `X402_PRICE`                           | `$0.01`                                                                      | price of one generation                                                                       |
| `X402_FACILITATOR_URL`                 | `https://x402.org/facilitator`, or the CDP facilitator when CDP keys are set | who verifies and settles                                                                      |
| `CDP_API_KEY_ID`, `CDP_API_KEY_SECRET` | —                                                                            | Coinbase Developer Platform API key: required for Base mainnet and for the CDP Bazaar listing |
| `PUBLIC_URL`                           | —                                                                            | `https://...` address of the service; written into the payment metadata                       |
| `X402_CONTACT_EMAIL`                   | —                                                                            | your e-mail in the OpenAPI `info.contact`; x402scan uses it to verify ownership               |
| `PORT`                                 | `8080`                                                                       | listen port                                                                                   |
| `MAX_DDL_BYTES`, `MAX_TABLES`          | `262144`, `300`                                                              | input limits                                                                                  |
| `X402_FREE`                            | —                                                                            | `1` turns payments off (local development only)                                               |

The server refuses to start with a missing or malformed wallet, a non-dollar price, or Base
mainnet on the testnet-only x402.org facilitator.

### Solana

With `X402_SOLANA_PAY_TO` set, the 402 answer offers two ways to pay the same price: USDC on
Base and USDC on Solana; the buyer's client picks the one its wallet holds. The Solana option
carries the facilitator's `feePayer`, so buyers need no SOL for fees. Mainnet goes with mainnet (Base + Solana) and test
networks with test networks (Base Sepolia + Solana devnet).

Use the wallet address (Phantom, Solflare, a CDP wallet), not a USDC token account. If the
facilitator does not list exact payments on that Solana network, Solana is turned off at start
with a warning and Base payments go on.

## Deploy with Docker

```sh
docker build -f x402pay/cmd/x402-server/Dockerfile -t dbengine-codegen .     # from the repository root
docker run -d --restart unless-stopped -p 8080:8080 \
  -e X402_PAY_TO=0xYourWallet \
  -e PUBLIC_URL=https://codegen.example.com \
  dbengine-codegen
```

The image is a static binary on `distroless/static` (about 35 MB) and runs as a non-root user.
Marketplaces need HTTPS; put a TLS proxy in front, for example Caddy:

```
codegen.example.com {
    reverse_proxy localhost:8080
}
```

## Launch plan

1. **Wallet.** Any EVM wallet you control on Base (Coinbase Wallet, MetaMask, a CDP wallet). Only
   its public address goes into `X402_PAY_TO`; the server never needs a private key.
2. **Testnet.** Deploy with the defaults (Base Sepolia, x402.org facilitator). Fund a separate
   buyer wallet with test USDC from Circle's testnet faucet and pay one call with any x402 client,
   for example with `x402pay/cmd/x402-call`:

   ```sh
   cd x402pay
   BUYER_PRIVATE_KEY=0x... go run ./cmd/x402-call -url https://gomc.dev/api/codegen/v1/generate
   ```

   It prints the status, the settlement (transaction hash) and the Bazaar indexing result from
   the `EXTENSION-RESPONSES` header.

   `-body file.json` sends another request, `-o file` writes the whole answer (a zip, JSON),
   `-max '$3'` allows a price above the x402 SDK's default limit of $1, and `-H "Name: value"`
   adds a header (a manage token: `-H "Authorization: Bearer ..."`).

3. **CDP keys.** Create an API key at [cdp.coinbase.com](https://cdp.coinbase.com) and set
   `CDP_API_KEY_ID` / `CDP_API_KEY_SECRET`. The server then uses the CDP facilitator
   (`https://api.cdp.coinbase.com/platform/v2/x402`), signing each call with a short-lived JWT.
   Check the public endpoint with CDP's validator: `POST https://api.cdp.coinbase.com/platform/v2/x402/validate`.
4. **Mainnet.** `X402_NETWORK=base`, keep the CDP keys, choose the price, redeploy.
5. **Solana (optional).** Add `X402_SOLANA_PAY_TO=<Solana wallet>` and redeploy; the start log
   lists the networks the route takes payments on.

## Getting listed

| Portal                                                               | How a service gets in                                                                                                                                                                                                                                                                                           |
|----------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| **CDP x402 Bazaar** and **[agentic.market](https://agentic.market)** | Automatic. The paid route declares the Bazaar discovery extension (input/output JSON Schema, example, service name, tags); the CDP facilitator indexes it after the first settled payment through it. Testnet payments through the CDP facilitator are indexed too. Indexing can take about 15 minutes.         |
| **[x402scan](https://www.x402scan.com/resources/register)**          | Enter the host (`gomc.dev`): it reads `/openapi.json` and `/.well-known/x402`, probes each paid route for its 402 challenge and lists the routes that pass. **Mainnet only** (Base, Solana): a Base Sepolia route is refused with "No supported networks". Set `X402_CONTACT_EMAIL` so it can verify ownership. |
| **[x402-list.com](https://x402-list.com)**                           | Imports Bazaar listings and also takes submissions on its website; it monitors uptime and the 402 envelope.                                                                                                                                                                                                     |
| **[Circle Agent Marketplace](https://agents.circle.com/services)**   | Reviewed by hand: submit the endpoint URL, payout wallet (sanctions-screened) and a short description through Circle's intake form; an OpenAPI spec is expected (`/openapi.json`).                                                                                                                              |

Discovery metadata must describe the service and must not contain instructions to agents;
listings with instruction-like text are blocked.

Text for listing forms:

- **Name:** dbEngine codegen
- **One line:** SQL DDL in, typed models and data-access code out (C# Dapper, Rust sqlx, Kotlin
  Exposed, C++ SOCI, Python DB-API) for PostgreSQL, MySQL, MariaDB, SQLite and Oracle.
- **Category:** developer tools / code generation
- **Payable endpoint:** `POST https://<your host>/v1/generate`, body as above, `200` with `files`.
- **Docs:** `https://<your host>/openapi.json` and this page.

## Operations

- Logs are JSON lines on stdout: one per request (method, path, status, ms) and one per
  generation (language, database, number of tables and files).
- Nothing is stored: each request generates into a temporary folder that is deleted before the
  answer is sent. The service has no database and never runs the generated code.
- Timeouts: 30 s to read a request, 90 s to write the answer, 60 s for facilitator calls.
