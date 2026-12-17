# AGENTS.md

Instructions for AI coding agents (Claude Code, Codex, Cursor, Copilot, Gemini, ...) working on
dbEngine. People are welcome to read it too; [CONTRIBUTING.md](CONTRIBUTING.md) has the same rules in
short.

## What this project is

dbEngine is a **database-first** Go toolkit, **not an ORM**. It reads a real database (or its
`CREATE TABLE` statements) and builds on what it finds:

- a schema-checked SQL builder over PostgreSQL (pgx), MySQL/MariaDB, SQLite and Oracle;
- declarative migrations from plain DDL files (PostgreSQL);
- code generators that write data access code in Go, C#, Rust, Kotlin, C++ and Python, each using
  the database's own types and SQL (see the table in [README.md](README.md#not-an-orm)), and a
  Protocol Buffers API with a Go gRPC/Connect server (`generators/proto`, [docs/protobuf.md](docs/protobuf.md));
- an importer of database designs (DBML, Mermaid erDiagram, Prisma, D2) that writes the DDL for
  each database (`generators/design`, `cmd/design2ddl`);
- an MCP server (`mcpserver`, `cmd/dbengine-mcp`) and a Claude Code plugin (`plugins/dbengine`);
- a pay-per-call HTTP API over the generators (`generators/codegenapi` + `x402pay`), live at
  `https://gomc.dev/api/codegen/`.

Keep that direction in every change: do not add entity annotations, object mapping layers or a
"one SQL for all databases" abstraction. When databases differ, generate the code each one does best.

## Map

| Path                                         | What is there                                                                              |
|----------------------------------------------|--------------------------------------------------------------------------------------------|
| `dbEngine/`                                  | interfaces (`Table`, `Column`, `Connection`), `DB`, SQL builder, DDL scanner, migrations   |
| `dbEngine/psql`                              | PostgreSQL over pgx                                                                        |
| `dbEngine/sqldb`                             | shared `database/sql` engine; `mysql`, `sqlite`, `oracle` plug a `Driver` into it          |
| `dbEngine/sqldb/sqldbtest`                   | conformance suite every `database/sql` database must pass                                  |
| `generators/schema`                          | language-neutral model: `FromDB` (live database), `FromDDL` (text), SQL per dialect        |
| `generators/go`                              | Go generator (quicktemplate in `tpl/*.qtpl`)                                               |
| `generators/{csharp,rust,kotlin,cpp,python}` | other languages, all on `generators/schema`                                                |
| `generators/proto`                           | `.proto` services per table, buf setup and a Go server (`grpc` or `connect` transport)     |
| `generators/design`                          | design formats → `Model` → DDL per database; golden files in `testdata/golden`             |
| `generators/codegenapi`                      | HTTP-framework-free API core: validation, generation into memory, OpenAPI                  |
| `x402pay/`                                   | separate Go module: x402 payments (net/http, fasthttp), `cmd/x402-server`, `cmd/x402-call` |
| `cmd/generate_db`                            | the CLI: `-lang go\|csharp\|rust\|kotlin\|cpp\|python\|proto`                              |
| `cmd/design2ddl`                             | the CLI: design file → DDL (`-driver`, `-migrations cfg/DB`)                               |
| `cmd/dbengine-mcp`                           | MCP server over stdio for Claude Code and other clients                                    |
| `mcpserver`                                  | MCP core (JSON-RPC, tools), stdio and HTTP transports                                      |
| `plugins/dbengine`                           | Claude Code plugin: `.mcp.json`, skills, commands; marketplace in `.claude-plugin/`        |
| `plugins/dbengine-gemini`                    | Gemini CLI extension: `gemini-extension.json`, `GEMINI.md`, the same skills, TOML commands |
| `apps/desktop`                               | desktop app (Wails, nested module): `go test -tags webkit2_41 ./...` there                 |
| `livedb`                                     | read the schema of a live database (all four drivers)                                      |
| `examples/`                                  | runnable programs; `examples/languages` has one per generated language                     |
| `docs/`                                      | user documentation, published to the wiki by `scripts/publish-wiki.sh`                     |

## Build and test

```sh
make check                      # gofmt check, go vet, unit tests: no database needed
go test ./generators/...        # generators only, fast
go test ./generators/design -update   # rewrite the golden DDL after an intended change; review the diff
(cd x402pay && go test ./...)   # the nested module

docker compose up -d            # PostgreSQL; `--profile all` adds MySQL, MariaDB, Oracle
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/dbengine?sslmode=disable"
export MYSQL_URL="root:root@tcp(127.0.0.1:3306)/dbengine"
export ORACLE_URL="oracle://dbengine:dbengine@127.0.0.1:1521/FREEPDB1"
make test-db test-other         # integration tests on real servers
make languages                  # regenerate and run the C#, Rust, Kotlin, C++, Python examples
make lint                       # golangci-lint, config in .golangci.yml
```

Database tests skip themselves when their URL variable is not set, so `go test ./...` always works.

## Rules for every change

1. **Prove it on a real database.** Generated code is done when it compiles *and* runs against every
   database it claims (insert returning the id, find, update, upsert on a unique column and on a
   composite key, a table without a key, a view, delete). Unit tests with `schematest.Sample` are
   not enough on their own.
2. **Output is deterministic.** `examples/languages/generate.sh` twice must give no `git diff`;
   CI checks it.
3. **Never lose data in migrations.** Type changes that can lose values are refused (`ErrArrayToScalar`), columns are
   never dropped automatically.
4. **No CGO** in database packages; the non-PostgreSQL drivers are pure Go.
5. **Generated code is idiomatic and clean** for its language: it passes that language's usual
   checks (`mypy --strict` and `ruff` for Python, `-Wall -Werror` for C++, nullable warnings for C#).
6. **Docs move with the code:** update `docs/`, the README tables, and add a line to the
   `Unreleased` section of `CHANGELOG.md`.
7. `gofmt` and `golangci-lint run` are clean; keep error messages lower-case and specific.
8. `.github/workflows` and `Makefile` changes are reviewed separately: keep them in their own commit.

## Open tasks

Good first contributions, each with a clear finish line. Open an issue or a pull request that names
the task.

| Task                                                                                                                     | Done when                                                                                                                                    |
|--------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------|
| **TypeScript generator** (`-lang typescript`): interfaces + repository over `pg`, `mysql2`, `better-sqlite3`, `oracledb` | runs against all five databases in `examples/languages/typescript`; `tsc --strict` clean                                                     |
| **Java generator** (`-lang java`): records + JDBC repository                                                             | the same checks; runs on JDK 21                                                                                                              |
| **Async Python** (`-lang python -async`): psycopg `AsyncConnection`, aiomysql, aiosqlite                                 | the Python checks with `asyncio`; `mypy --strict` clean                                                                                      |
| **SQL Server** database package on `dbEngine/sqldb`                                                                      | passes `sqldbtest`; `schema.FromDB` and `FromDDL` agree on SQL Server DDL                                                                    |
| **DDL migrations for MySQL/MariaDB**                                                                                     | `examples/migrations` scenarios pass on MySQL 8.4 and MariaDB 11                                                                             |
| **Design import: more formats** (Atlas HCL, Liquibase changelog, SQLAlchemy/Django models) in `generators/design`        | a shop fixture in the format gives the same tables and references as `testdata/shop.d2` (`TestSameDesign`) and applies on all five databases |
| **`generate_db -design file`**: design file → code in one step, through `design.Model` and `schema.FromDDL`              | the same code as `design2ddl` + database + `generate_db` for the `generators/design` fixtures                                                |
| **`generate_db -ddl file.sql`**: generate without a database, through `schema.FromDDL`                                   | same output as generating from the live database for the fixtures in `generators/schema`                                                     |
| **Go generator from `schema.Schema`** so Go code can come from DDL and the HTTP API                                      | `examples/codegen` regenerates byte for byte                                                                                                 |

## Using dbEngine from an agent

- Claude Code: `/plugin marketplace add ruslanBik4/dbEngine` and `/plugin install dbengine@dbengine`.
  Other MCP clients: `dbengine-mcp` over stdio, or `https://gomc.dev/api/codegen/mcp` (free tools).

- Generate code over HTTP: `POST https://gomc.dev/api/codegen/v1/generate` with
  `{"database": "postgres", "language": "python", "ddl": "CREATE TABLE ..."}`. It answers
  `402 Payment Required` with x402 terms (USDC); an x402 client pays and repeats the request.
  `POST /api/codegen/v1/preview` is free and shows the tables, types and keys read from the DDL.
  Send `{"language": "python", "design": "<DBML, Mermaid erDiagram, Prisma or D2>"}` instead of `ddl`
  to start from a design: the answer also carries the DDL made for the database.
- Have a design, no database: `design2ddl -driver <db> design.dbml` (also `.mmd`, `.prisma`, `.d2`, or a
  Markdown file with a ```` ```mermaid ```` block) prints the DDL; `-migrations cfg/DB` writes PostgreSQL
  migration files. The DDL also goes straight into the hosted API above.
- Discovery: [OpenAPI](https://gomc.dev/openapi.json), [`/.well-known/x402`](https://gomc.dev/.well-known/x402),
  [llms.txt](llms.txt).
