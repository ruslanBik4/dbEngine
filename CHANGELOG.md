# Changelog

All notable changes to this project are documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added: Protocol Buffers API with a Go server (`-lang proto`)

- `generators/proto`: a `.proto` file per table with a row message and a service (Get, List,
  Create, Update with a field mask, Upsert, Delete, as the table allows), the buf setup
  (`buf.yaml` with STANDARD lint, `buf.gen.yaml`, Makefile) and a Go server over `database/sql`
  for PostgreSQL, MySQL/MariaDB, SQLite and Oracle, with `cmd/server` (reflection; health for gRPC).
- The transport is an option: `grpc` (grpc-go, default) or `connect` (connect-go: gRPC, gRPC-Web
  and HTTP/JSON on one handler).
- Types: Timestamp for timestamps, Value for JSON, exact decimals as strings, `repeated` for
  PostgreSQL arrays, MySQL unsigned integers; nullable and defaulted columns are `optional`, and
  unset fields of defaulted columns are left to the database on insert and upsert.
- Field numbers are stable: an existing `.proto` file keeps its numbers, dropped columns become
  `reserved`. Edited scaffolding (go.mod, Makefile, README, cmd/server) is not overwritten.
- Wired into `cmd/generate_db` (`-lang proto -transport -module`), the codegen API and x402
  service (`language: proto`, `transport`, `module`), the MCP `generate_code` tool (with `dst_dir`
  it generates in place, keeping numbers) and the desktop app. Guide: `docs/protobuf.md`.

### Added: Gemini CLI extension

- `plugins/dbengine-gemini`: the Claude plugin for Gemini CLI — the `dbengine` MCP server (same
  launcher, release download checked with SHA-256 or `go install`), the skills `database-design`
  and `dbengine`, `GEMINI.md`, and `/dbengine:design2ddl`, `/dbengine:generate`, `/dbengine:schema`
  as TOML commands. `DATABASE_URL` and `DBENGINE_MCP` are extension settings. Guide:
  `docs/gemini-extension.md`.

### Added: the gozaurus-backend plugin; x402-call can buy

- `plugins/gozaurus-backend`, the second plugin of this marketplace: Go backends from a design
  with the gozaurus backend generator at gomc.dev. It connects to the hosted MCP server (`backend_preview`). Its skill
  `backend-generator` and the commands `preview`, `source`,
  `deploy` and `manage` cover writing the request, paying with x402 and handling a hosted
  backend. Claude never handles the wallet key.
- `x402pay/cmd/x402-call`:
    - `-o file` writes the whole answer (a zip, JSON); without it, the start is printed as before
    - `-max '$3'` allows a payment above the x402 SDK's default limit of $1
    - `-H "Name: value"` adds headers (the manage token of a deploy)
    - `-timeout` sets how long to wait for the answer
    - tested against the paywall with a $3 route: refused without `-max`, paid once with it

### Added: draw.io, PlantUML and OpenAPI designs

- `generators/design` reads three more formats; `design.Formats` lists all seven, and
  `design.NormalizeFormat` takes aliases (`draw.io`, `puml`, `swagger`, `mmd`...):
    - `drawio` (`ParseDrawio`): draw.io / diagrams.net files, plain or compressed pages, several
      pages, or a bare `<mxGraphModel>`. Tables are the Entity Relation shapes (Table rows, Entity
      lists); connectors between rows or tables are foreign keys.
    - `plantuml` (`ParsePlantUML`): IE diagrams: `entity` / `class` / `table(...)`, fields above the
      separator as the key, `<<PK>>` `<<FK>>` `<<unique>>` `<<generated>>`, crow's-foot relationships.
    - `openapi` (`ParseOpenAPI`): `components.schemas` of OpenAPI 3.0/3.1 or `definitions` of
      Swagger 2, YAML or JSON. Object schemas become tables, `$ref` properties foreign keys, and
      enums enum types.
- `Detect` finds them by extension (`.drawio`, `.puml`) and by content (`<mxfile`, `@startuml`,
  `openapi:` / `swagger:`). `codegenapi`, the MCP tools and `design2ddl` take them.
- New test designs with golden DDL for the four databases. The PostgreSQL DDL was applied to
  PostgreSQL 16; the other databases were not checked live.

### Added: x402pay paywall for any route

- `x402pay.NewRoute(cfg, path, route, facilitator)` and `x402pay.RoutesOf` take payments for another
  paid POST route, with its own price (`cfg.Price`) and marketplace metadata (`x402pay.Route`: name,
  description, tags, answer MIME type, example request and answer, JSON Schemas). `New` and `Routes`
  are unchanged: they are `NewRoute`/`RoutesOf` with `CodegenRoute()`. Used by the gozaurus backend
  generator (`/api/backend/v1/source`, a zip).

### Added: database designs to DDL

- `generators/design` and `cmd/design2ddl` read a database design written in DBML (dbdiagram.io,
  dbdocs, ChartDB), Mermaid `erDiagram` (also from a Markdown file), Prisma schema or D2 `sql_table`
  shapes, and write the `CREATE TABLE` DDL for PostgreSQL, MySQL/MariaDB, SQLite or Oracle with each
  database's types: serial/`AUTO_INCREMENT`/rowid/identity columns, enums as `CREATE TYPE`, `ENUM`
  or `CHECK`, arrays, defaults, comments, unique keys, indexes and foreign keys in dependency order (cycles closed with
  `ALTER TABLE`). `-migrations cfg/DB` writes PostgreSQL files for dbEngine
  migrations, so `generate_db` can create the database and write the code. Many-to-many references
  become junction tables; Mermaid foreign keys are found from the relationships. Checked on live
  PostgreSQL 16, MySQL 8.4, MariaDB 11.8, SQLite and Oracle 23ai. Guide: `docs/design-import.md`.

### Added: desktop app

- `apps/desktop`: dbEngine codegen for Windows, macOS and Linux (Wails v2, a nested module). Designs,
  `CREATE TABLE` statements or a live database → DDL for the chosen database, a table preview,
  C#/Rust/Kotlin/C++/Python code, dbEngine migration files; open and save dialogs; Ukrainian and
  English. Packaging for the Snap Store, Flathub, the Microsoft Store (MSIX) and the Mac App Store (sandbox
  entitlements), store screenshots, and the `release desktop app` workflow.
  Guide: `docs/desktop-app.md`.
- `livedb`: `ReadSchema`, `DriverOf`, `Redact` — reading a live database's schema, shared by
  `cmd/dbengine-mcp` and the desktop app.

### Added: Claude Code plugin and MCP server

- `mcpserver`: dbEngine as a Model Context Protocol server without a framework (`Handle`,
  `ServeStdio`, `ServeHTTP`), with the tools `design_to_ddl`, `preview`, `generate_code` and
  `read_schema` (a live database, when the program gives `Options.ReadSchema`).
- `cmd/dbengine-mcp`: the stdio server for Claude Code and other clients; reads PostgreSQL, MySQL,
  MariaDB, SQLite and Oracle, writes files only inside the project, `-http` for Streamable HTTP.
- `plugins/dbengine` and `.claude-plugin/marketplace.json`: the Claude Code plugin with the server,
  the skills `database-design` and `dbengine`, and `/dbengine:design2ddl`, `/dbengine:generate`,
  `/dbengine:schema`. The server binary comes from the GitHub release (SHA-256 checked) or
  `go install`. Guide: `docs/claude-plugin.md`.
- The code generation API serves the free MCP tools at `/mcp` (`codegenapi.MCPPath`).
- `codegenapi.NormalizeLanguage` for schemas that do not come from DDL.
- `X402_CONTACT_EMAIL` (`x402pay.Config.ContactEmail`, `codegenapi.Payment.Contact`) puts the
  owner's e-mail into the OpenAPI `info.contact`, which x402scan uses to verify ownership.

### Added: designs in the code generation API

- `codegenapi.Request` takes `design` (DBML, Mermaid erDiagram, Prisma, D2) and `format` in place of
  `ddl`; `database` then defaults to the one the design names, else postgres. `/v1/generate` answers
  the generated `ddl` with the files; the free `/v1/preview` answers it with the tables (`codegenapi.PreviewOf`). The
  JSON Schema, OpenAPI, description and tags say so, for agents and
  x402 indexers. `x402pay` requires dbEngine v1.2.25.

### Fixed: migrations

- A column written as `DEFAULT 1 NOT NULL` (the order `pg_dump` uses) made the migration run
  `SET DEFAULT 1 NOT NULL` on every start and fail; a function default such as `now()` or
  `gen_random_uuid()` lost its brackets. New `dbEngine.DefaultOf` reads the default up to the next
  constraint.
- Tables and columns named with a reserved word (`user`, `order`) or in mixed case were altered
  without quotes. New `dbEngine.QuoteName`; `COMMENT ON TABLE "name"` is recognised too.

### Docs

- README: dbEngine is presented as database-first, not an ORM, with what the generated code uses
  on each database; new "For AI agents" section.
- `AGENTS.md` (project map, commands, rules and open tasks for coding agents) and `llms.txt`.

### Added: Python code generation

- `generate_db -lang python` (and `"language": "python"` in the code generation API) writes a Python
  package: a `@dataclass` and a repository per table (`select_all`, `select`, `find`, `insert`, `update`,
  `upsert`, `delete`) with plain SQL over a DB-API 2.0 connection: psycopg 3, PyMySQL, sqlite3 or
  python-oracledb. Checked against PostgreSQL, MySQL, MariaDB, SQLite and Oracle; the code passes
  `mypy --strict` and `ruff`. Example in `examples/languages/python`.

### Added: paid code generation API (x402)

- `generators/codegenapi`: the C#, Rust, Kotlin and C++ generators as an HTTP API core without a
  framework: request validation, generation into memory, preview of the tables read from the DDL,
  JSON Schemas, examples and OpenAPI document.
- `x402pay` (own Go module): pay-per-call in USDC with the x402 protocol (Base Sepolia by default,
  Base mainnet with CDP keys) for the generate route, with Bazaar discovery metadata so x402
  marketplaces can index it. `Paywall.Middleware()` for net/http, `Paywall.Wrap()` for fasthttp and
  httpgo handlers; requests that fail validation are not charged.
- `x402pay/cmd/x402-server`: the standalone server (`POST /v1/generate` paid, `POST /v1/preview`,
  `GET /`, `GET /openapi.json`, `GET /healthz`), Dockerfile, guide `docs/x402-service.md`.
- `schema.FromDDL`: reads tables, types, primary keys, unique keys, identity/serial/auto
  increment columns and comments from DDL text for all five databases, without a connection.
  Checked to give the same result as `schema.FromDB` on live PostgreSQL, MySQL, MariaDB, SQLite
  and Oracle, including `pg_dump -s`, `mysqldump` and `mariadb-dump` output.
- `dbEngine.ParseCreateTable`, `dbEngine.SplitStatements`, `dbEngine.SplitTopLevel`: the DDL
  scanner of the migrations, exported.

### Added: code generation for C#, Rust, Kotlin and C++

- `generate_db -lang csharp|rust|kotlin|cpp [-package name]` writes the data access layer in
  other languages: C# with Dapper, Rust with sqlx, Kotlin with JetBrains Exposed and C++17 with
  SOCI. Each table gets a row type and select all / select / find / insert (returning the new id) /
  update / upsert / delete. Every combination is tested against real PostgreSQL, MySQL, MariaDB,
  SQLite and Oracle servers. C++ on Oracle is compile-tested only; sqlx has no Oracle driver.
- `generators/schema`: a language-neutral model of tables, columns, keys and logical types, with
  the dialect SQL of each statement, shared by the new generators.
- `examples/languages`: the same program in all four languages; CI generates, builds and runs it.
- Guide `docs/other-languages.md`.

### Added: MySQL, MariaDB, SQLite and Oracle

- New packages `dbEngine/mysql` (MySQL and MariaDB), `dbEngine/sqlite` (pure Go,
  modernc.org/sqlite) and `dbEngine/oracle` (pure Go, go-ora). They read tables, views,
  columns, keys, indexes and foreign keys, and support every table method and query option.
- `dbEngine/sqldb`: the shared `database/sql` engine of these packages; a new database
  needs only a `sqldb.Driver` and a `dbEngine.Dialect`.
- `dbEngine/sqldb/sqldbtest`: conformance test suite run against every database.
- `dbEngine.Dialect`: SQLBuilder asks the table's dialect for placeholders, quoting,
  paging, regular expressions and upserts. PostgreSQL output is unchanged.
- `cmd/generate_db -driver postgres|mysql|sqlite|oracle`, with a generated code
  flavour for the new databases (typed `Fields` structs with `sql.Null*` for nullable
  columns, `SelectAll`, `Insert`/`Upsert`/`Update` from `Record`).
- `dbEngine.ErrMigrationsNotSupported`: `NewDB` with `CfgDB.PathCfg` on a database
  other than PostgreSQL.
- Examples `multidb` and `codegen-sqlite`, guide `docs/databases.md`, compose profiles
  and CI jobs for MySQL, MariaDB and Oracle.

### Fixed (found while adding the new databases)

- `Upsert` without a conflict target prefers a unique index made of the inserted columns.
  Before, the first unique index (often the primary key, which is not inserted) was used,
  so a duplicate on another unique column failed instead of updating.
- `Where` accepts numbers next to brackets in templates (`"(age > %s + 10)"`).

### Fixed

- Migrations: a default value with brackets (`jsonb NOT NULL DEFAULT '[]'`) no longer
  makes a column look like an array, which caused
  `cannot cast type jsonb[] to jsonb` on start.
- Migrations: an array column changed to `json`/`jsonb` is converted with
  `to_json`/`to_jsonb` and keeps every element.
- Migrations: the default of a column is restored after its type is changed.
- Migrations: new enum values in any position are added (before, only a value
  at the first position was applied; the others were just logged).
- `NewDB` no longer panics with a nil map when `CfgCreator.RecreateMaterView` is set.
- `Where` accepts standalone two-character operators (`>=`, `<>`, `<=`) inside
  template conditions.
- `csv.NewCsvRows` uses `,` as the default delimiter (it was `\0`).
- `cmd/generate_db` is now a `main` package, parses its flags, reads DDL from
  `<src_path>/DB` and writes to `-dst_path` (it used `cfg/DB/DB` and `db/db`).
- The generator no longer switches the logs package into debug mode.
- `_json`/`_jsonb` columns are recognised (no more "Can't define unknown type!" noise).

### Changed

- Migrations: changing an array column to a non-JSON scalar type is refused
  with `ErrArrayToScalar`, because only the first element could be kept.
  Convert such columns by hand.
- Generated code is formatted with `go/format`, and leftover `%s` placeholders in
  its comments are fixed.

### Added

- `psql.Conn.CopyFromCSV(ctx, ...)` with a plain `context.Context`
  (`CopyCSV` with `*fasthttp.RequestCtx` remains).
- `cmd/generate_db -db_url` (default `$DATABASE_URL`); a missing `creator.yaml` is allowed.
- Package documentation, runnable examples for the SQL builder, `examples/`
  programs (quickstart, migrations, codegen), `docs/` guides, `docker-compose.yml`.
- GitHub Actions CI against PostgreSQL 16, 17 and 18; golangci-lint v2 config.
- `go generate ./generators/...` rebuilds the quicktemplate files.

## [1.2.20] and earlier

See the [git history](https://github.com/ruslanBik4/dbEngine/commits/master) and
[tags](https://github.com/ruslanBik4/dbEngine/tags).

[Unreleased]: https://github.com/ruslanBik4/dbEngine/compare/v1.2.20...HEAD
[1.2.20]: https://github.com/ruslanBik4/dbEngine/releases/tag/v1.2.20
