# Changelog

All notable changes to this project are documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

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
