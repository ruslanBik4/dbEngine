# dbEngine

[![CI](https://github.com/ruslanBik4/dbEngine/actions/workflows/ci.yml/badge.svg)](https://github.com/ruslanBik4/dbEngine/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ruslanBik4/dbEngine.svg)](https://pkg.go.dev/github.com/ruslanBik4/dbEngine/dbEngine)
[![Go Report Card](https://goreportcard.com/badge/github.com/ruslanBik4/dbEngine)](https://goreportcard.com/report/github.com/ruslanBik4/dbEngine)
[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-blue.svg)](LICENSE)

**Database-first toolkit for Go — not an ORM.** dbEngine reads the database you already have (PostgreSQL, MySQL/MariaDB,
SQLite, Oracle — or just their `CREATE TABLE` statements) and gives you
a schema-checked SQL builder, declarative migrations from plain DDL files (PostgreSQL), and generated
code in Go, C#, Rust, Kotlin, C++ and Python that follows each database's own types and SQL — or a
Protocol Buffers API with a ready Go gRPC/Connect server.
No database yet? Start from a design in DBML (dbdiagram.io), Mermaid, Prisma, D2, draw.io, PlantUML or an OpenAPI
document.

```go
users := db.Tables["users"]

err := users.SelectAndRunEach(ctx, printRow,
dbEngine.ColumnsForSelect("id", "name"),
dbEngine.WhereForSelect(">=age", "~email"),
dbEngine.ArgsForSelect(18, "@example.com$"),
dbEngine.OrderBy("name"),
)
// SELECT id,name FROM users WHERE age >= $1 AND email ~ $2 order by name
```

## Not an ORM

An ORM starts from your classes and bends the database to fit them: one mapping for every database,
the lowest common denominator of types, and SQL you do not see. dbEngine goes the other way:

- **The database is the source of truth.** dbEngine reads the live schema — tables, columns, keys,
  unique indexes, enums, functions — and works from that. There are no entity annotations, no
  mapping DSL, no session, no change tracking, no lazy loading.
- **Every database keeps its own strengths.** The generated code is written for the database it was
  read from, not for an abstract one:

  | Database   | What the generated code uses                                                                                                      |
  |------------|-----------------------------------------------------------------------------------------------------------------------------------|
  | PostgreSQL | `RETURNING`, `ON CONFLICT`, arrays as slices/lists, `jsonb`, `uuid`, enums and domains cast in SQL, PL/pgSQL functions as methods |
  | MySQL      | `UNSIGNED` as unsigned types, `TINYINT(1)` as bool, `ON DUPLICATE KEY UPDATE`, `LAST_INSERT_ID()`, `TIME` as a time of day        |
  | Oracle     | identity columns with `RETURNING … INTO`, `MERGE`, upper-case identifiers, `DATE` with its time part, LOBs                        |
  | SQLite     | `INTEGER PRIMARY KEY` as the rowid, `RETURNING`, affinity-aware reads of dates, booleans and decimals                             |

- **The SQL stays visible.** Generated repositories keep every statement in a public constant you can read, log and
  extend, and the query builder writes plain SQL checked against the real columns.
- **Each language gets its native library**, not a port of a Go API: Dapper for C#, sqlx for Rust,
  Exposed for Kotlin, SOCI for C++, dataclasses + DB-API for Python.

## Why dbEngine

- **Your schema lives in git.** Keep `CREATE TABLE` files in the repository. On start,
  dbEngine compares them with the live database and adds columns, changes types,
  defaults and `NOT NULL`, updates indexes, enums, views, functions and roles.
  No numbered migration files, no down scripts.
- **Safe by default.** Columns are never dropped automatically, and type changes that
  could lose data (array → scalar) are refused with a clear error.
- **Queries are checked against the real schema.** A typo in a column name fails
  in Go before any SQL reaches the server.
- **One API, several databases.** The same table methods and query options work on
  PostgreSQL (pgx), MySQL/MariaDB, SQLite and Oracle; each database has its own package
  and SQL dialect. The non-PostgreSQL drivers are pure Go (no CGO).
- **Typed code when you want it, in six languages.** `cmd/generate_db` writes a struct per
  table for Go (and, for PostgreSQL, a method per PL/pgSQL function), and the data access
  layer for C# (Dapper), Rust (sqlx), Kotlin (Exposed), C++ (SOCI) and Python (dataclasses + DB-API).
- **An API in one command.** `-lang proto` writes a `.proto` file with a CRUD service per table, the buf
  setup and a Go server (grpc-go or connect-go) over `database/sql`; field numbers stay stable across
  schema changes. See [docs/protobuf.md](docs/protobuf.md).
- **Start from a design.** `cmd/design2ddl` turns a DBML (dbdiagram.io), Mermaid `erDiagram`, Prisma
  or D2 diagram into `CREATE TABLE` DDL written for PostgreSQL, MySQL/MariaDB, SQLite or Oracle.
- **Batteries for data loading:** `COPY` from CSV and an Excel importer (`.xlsx` and legacy `.xls`).

## Install

```sh
go get github.com/ruslanBik4/dbEngine
```

Requires Go 1.27+. CI runs the tests against PostgreSQL 16, 17 and 18, MySQL 8.4, MariaDB 11,
Oracle 23ai Free and SQLite.

## Quick start

Describe a table in `cfg/DB/table/users.ddl`:

```sql
CREATE TABLE users
(
  id    SERIAL            NOT NULL,
  name  character varying NOT NULL,
  email character varying NOT NULL,
  age   integer,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX IF NOT EXISTS users_email_idx ON users (email);
```

Open the database. The table is created on the first run and kept in sync after that:

```go
package main

import (
  "context"
  "fmt"
  "log"
  "os"

  "github.com/ruslanBik4/dbEngine/dbEngine"
  "github.com/ruslanBik4/dbEngine/dbEngine/psql"
)

func main() {
  cfg := dbEngine.CfgDB{
    Url:       os.Getenv("DATABASE_URL"), // empty: use PGHOST, PGUSER, ... variables
    GetSchema: &struct{}{},               // read tables, types and functions
    PathCfg:   new("cfg/DB"),             // apply the DDL files first
  }
  ctx := context.WithValue(context.Background(), dbEngine.DB_SETTING, cfg)

  db, err := dbEngine.NewDB(ctx, psql.NewConn(nil, nil, nil))
  if err != nil {
    log.Fatal(err)
  }

  users := db.Tables["users"]

  id, err := users.Insert(ctx,
    dbEngine.Columns("name", "email", "age"),
    dbEngine.Values("Ann", "ann@example.com", 34),
  )
  if err != nil {
    log.Fatal(err)
  }
  fmt.Println("new id:", id)

  // Upsert finds the conflict target itself: primary key or first unique index.
  _, err = users.Upsert(ctx,
    dbEngine.Columns("name", "email"),
    dbEngine.Values("Ann Smith", "ann@example.com"),
  )
  if err != nil {
    log.Fatal(err)
  }

  err = users.SelectAndRunEach(ctx,
    func(values []any, _ []dbEngine.Column) error {
      fmt.Println(values...)
      return nil
    },
    dbEngine.ColumnsForSelect("id", "name"),
    dbEngine.WhereForSelect(">=age"),
    dbEngine.ArgsForSelect(18),
  )
  if err != nil {
    log.Fatal(err)
  }
}
```

The full program is in [examples/quickstart](examples/quickstart). Start a database with `docker compose up -d`.

## MySQL, MariaDB, SQLite, Oracle

Only the connection changes; tables and options are the same:

```go
cfg := dbEngine.CfgDB{Url: "mysql://user:pass@localhost:3306/app", GetSchema: &struct{}{}}
db, err := dbEngine.NewDB(context.WithValue(ctx, dbEngine.DB_SETTING, cfg), mysql.NewConn())
// sqlite.NewConn() with Url "file:app.db", oracle.NewConn() with "oracle://user:pass@host:1521/service"

products := db.Tables["products"]
_, err = products.Upsert(ctx, // ON DUPLICATE KEY UPDATE on MySQL, MERGE on Oracle, ON CONFLICT on SQLite
dbEngine.Columns("sku", "title", "price"),
dbEngine.Values("MS-02", "Wireless mouse", 24.90))
```

DDL-file migrations are PostgreSQL only. See [docs/databases.md](docs/databases.md) for URLs,
type mapping and the SQL each dialect writes, and [examples/multidb](examples/multidb) for one
program that runs on all of them.

## Migrations from DDL files

```
cfg/DB/
├── roles/   CREATE ROLE ...           created only when missing
├── types/   CREATE TYPE ... AS ENUM   new enum values are added in place
├── table/   one CREATE TABLE per file new columns added, changed ones altered
├── view/    CREATE OR REPLACE VIEW    replaced, dropped and recreated if needed
└── func/    CREATE OR REPLACE FUNCTION  replaced, recreated if the signature changed
```

On every start the folders are applied in this order. For a table that already
exists, dbEngine works out the `ALTER TABLE` statements from the difference:

| You change in the file        | dbEngine runs                                                          |
|-------------------------------|------------------------------------------------------------------------|
| add a column                  | `ADD COLUMN`; a new `NOT NULL` column is filled with its default first |
| change type or length         | `ALTER COLUMN ... TYPE ... USING col::type`, keeping the default       |
| `text` → `text[]`             | `USING array[col]`                                                     |
| `jsonb[]` → `jsonb`           | `USING to_jsonb(col)` (every element is kept)                          |
| `text[]` → `text`             | **refused** (`ErrArrayToScalar`): convert by hand                      |
| change default / nullability  | `SET DEFAULT`, `SET NOT NULL`, `DROP NOT NULL`                         |
| remove a column from the file | nothing: columns are never dropped automatically                       |
| type change blocked by a view | the view is dropped, the change retried, and `view/` recreates it      |

Indexes, constraints and comments in the same file are compared and updated as well.
See [docs/migrations.md](docs/migrations.md) and [examples/migrations](examples/migrations).

## Query builder

All table methods (`Select*`, `Insert`, `Update`, `Upsert`, `Delete`) take the same options:

| Option                                                         | Meaning                                            |
|----------------------------------------------------------------|----------------------------------------------------|
| `ColumnsForSelect(...)` / `Columns(...)`                       | columns to select / to write                       |
| `WhereForSelect(...)` / `Where(...)`                           | filter columns, optionally with an operator prefix |
| `ArgsForSelect(...)` / `Args(...)` / `Values(...)`             | values for the placeholders                        |
| `OrderBy("name", "age desc")`, `Offset(n)`, `FetchOnlyRows(n)` | ordering and paging                                |
| `InsertOnConflict("id")`, `InsertOnConflictDoNothing()`        | conflict handling                                  |

Operator prefixes in `Where`: `>`, `<`, `>=`, `<=`, `<>`, `~` (regexp), `~*` (case-insensitive regexp),
`$` (ends with), `^` (contains), `@>` and others. Argument types matter too: a slice gives
`= ANY($1)`, `nil` gives `IS NULL`, and a range checks containment. Complex conditions are
templates: `Where("(age >= %s OR name = %[1]s)")`.
See [docs/query-builder.md](docs/query-builder.md); every case there is a runnable example on
[pkg.go.dev](https://pkg.go.dev/github.com/ruslanBik4/dbEngine/dbEngine#pkg-examples).

## From a design to a database

Draw the schema where you like to — [dbdiagram.io](https://dbdiagram.io) (DBML), a Mermaid
`erDiagram` in a README, a Prisma schema, a D2 diagram — and let dbEngine build it on the database you
choose, with that database's types:

```sh
go install github.com/ruslanBik4/dbEngine/cmd/design2ddl@latest
design2ddl -driver mysql shop.dbml > shop.sql          # or postgres | sqlite | oracle | all
design2ddl -migrations cfg/DB shop.prisma              # PostgreSQL files for dbEngine migrations
go run github.com/ruslanBik4/dbEngine/cmd/generate_db -db_url "$DATABASE_URL" -src_path cfg \
    -lang python -dst_path ./shop_db                   # creates the tables, then writes the code
```

One `int [pk, increment]` becomes `serial`, `AUTO_INCREMENT`, the SQLite rowid or an Oracle identity
column; an enum becomes `CREATE TYPE`, `ENUM(...)` or a `CHECK`; references come in dependency order.
See [docs/design-import.md](docs/design-import.md).

Prefer a window? The **dbEngine codegen** desktop app ([`apps/desktop`](apps/desktop)) does the same for
Windows, macOS and Linux, offline, and also reads live databases: see [docs/desktop-app.md](docs/desktop-app.md).
## Code generation

```sh
go run github.com/ruslanBik4/dbEngine/cmd/generate_db -db_url "$DATABASE_URL" -src_path cfg -dst_path ./db
# other databases: -driver mysql | sqlite | oracle
```

```go
database, _ := db.NewDatabase(ctx, nil, nil)
users, _ := database.NewUsers(ctx)
all, _ := users.SelectAll(ctx, dbEngine.OrderBy("name")) // []*db.UsersFields
for _, u := range all {
fmt.Println(u.Id, u.Name, u.Email)
}
```

See [docs/code-generation.md](docs/code-generation.md), [examples/codegen](examples/codegen) (PostgreSQL) and
[examples/codegen-sqlite](examples/codegen-sqlite) (SQLite, no server needed).

The same command writes C#, Rust, Kotlin, C++ and Python code from any of the databases:

```sh
go run github.com/ruslanBik4/dbEngine/cmd/generate_db -driver mysql -db_url "$MYSQL_URL" \
    -lang csharp -package Shop.Data -dst_path ./Data     # or -lang rust | kotlin | cpp | python
```

| `-lang`  | Library | Generated per table                                                                                                   |
|----------|---------|-----------------------------------------------------------------------------------------------------------------------|
| `csharp` | Dapper  | row class + repository with `SelectAllAsync`, `FindAsync`, `InsertAsync`, `UpdateAsync`, `UpsertAsync`, `DeleteAsync` |
| `rust`   | sqlx    | `FromRow` struct + async `select_all`, `find`, `insert`, `update`, `upsert`, `delete`                                 |
| `kotlin` | Exposed | `Table` object + data class + repository                                                                              |
| `cpp`    | SOCI    | struct + `select_all`, `find`, `insert`, `update`, `upsert`, `remove`                                                 |
| `python` | DB-API  | `@dataclass` + repository with `select_all`, `select`, `find`, `insert`, `update`, `upsert`, `delete`                 |

See [docs/other-languages.md](docs/other-languages.md) and [examples/languages](examples/languages).

Or an API: `-lang proto` (with `-transport grpc|connect`) writes `.proto` files with a Get/List/Create/Update/Upsert/Delete
service per table, the buf setup and a Go server over `database/sql` that runs as it is — see
[docs/protobuf.md](docs/protobuf.md).

No database at hand? `schema.FromDDL` reads the same tables from `CREATE TABLE` statements (including `pg_dump -s` and
`mysqldump --no-data` output), and
[`generators/codegenapi`](generators/codegenapi) turns the generators into an HTTP API that
[`x402pay`](x402pay) sells to AI agents (USDC per call over [x402](https://www.x402.org)), standalone or inside your own
server — see [docs/x402-service.md](docs/x402-service.md).

## Documentation

|                                                                             |                                                                          |
|-----------------------------------------------------------------------------|--------------------------------------------------------------------------|
| [Getting started](docs/getting-started.md)                                  | install, connect, first queries                                          |
| [Databases](docs/databases.md)                                              | PostgreSQL, MySQL/MariaDB, SQLite, Oracle: URLs, dialects, types, limits |
| [Migrations](docs/migrations.md)                                            | the DDL folder layout and what is changed automatically                  |
| [Query builder](docs/query-builder.md)                                      | options, operators, scanning results                                     |
| [Code generation](docs/code-generation.md)                                  | `cmd/generate_db` and the generated API                                  |
| [Other languages](docs/other-languages.md)                                  | generated C#, Rust, Kotlin, C++ and Python code                          |
| [Protobuf API](docs/protobuf.md)                                            | `.proto` services per table and a Go gRPC/Connect server                 |
| [From a design](docs/design-import.md)                                      | DBML, Mermaid, Prisma, D2 → `CREATE TABLE` for every database            |
| [Claude plugin and MCP](docs/claude-plugin.md)                              | the dbengine Claude Code plugin, the MCP server and its tools            |
| [Gemini CLI extension](docs/gemini-extension.md)                            | the same server, skills and commands for Gemini CLI                      |
| [Desktop app](docs/desktop-app.md)                                          | dbEngine codegen for Windows, macOS and Linux; store packages            |
| [Paid codegen API](docs/x402-service.md)                                    | the generators as an x402 pay-per-call HTTP service                      |
| [Configuration](docs/configuration.md)                                      | `CfgDB`, connection options, environment variables                       |
| [Importing data](docs/importing-data.md)                                    | CSV `COPY` and the Excel importer                                        |
| [Troubleshooting](docs/troubleshooting.md)                                  | common errors and what they mean                                         |
| [API reference](https://pkg.go.dev/github.com/ruslanBik4/dbEngine/dbEngine) | pkg.go.dev                                                               |

## Packages

| Package                                                                                                                                                    |                                                                                                  |
|------------------------------------------------------------------------------------------------------------------------------------------------------------|--------------------------------------------------------------------------------------------------|
| [`dbEngine`](dbEngine)                                                                                                                                     | interfaces, `DB`, migrations, SQL builder                                                        |
| [`dbEngine/psql`](dbEngine/psql)                                                                                                                           | PostgreSQL implementation over a pgx pool, LISTEN/NOTIFY                                         |
| [`dbEngine/mysql`](dbEngine/mysql)                                                                                                                         | MySQL and MariaDB                                                                                |
| [`dbEngine/sqlite`](dbEngine/sqlite)                                                                                                                       | SQLite, pure Go                                                                                  |
| [`dbEngine/oracle`](dbEngine/oracle)                                                                                                                       | Oracle Database 12c+, pure Go                                                                    |
| [`dbEngine/sqldb`](dbEngine/sqldb)                                                                                                                         | shared `database/sql` engine of the three above; add a database here                             |
| [`dbEngine/csv`](dbEngine/csv)                                                                                                                             | CSV files as tables, streaming `COPY`                                                            |
| [`dbEngine/excel`](dbEngine/excel)                                                                                                                         | import `.xlsx`/`.xls` worksheets into a table                                                    |
| [`generators/go`](generators/go)                                                                                                                           | Go code generator used by `cmd/generate_db`                                                      |
| [`generators/csharp`](generators/csharp), [`rust`](generators/rust), [`kotlin`](generators/kotlin), [`cpp`](generators/cpp), [`python`](generators/python) | generators for other languages, on the language-neutral [`generators/schema`](generators/schema) |
| [`generators/proto`](generators/proto)                                                                                                                     | `.proto` files, buf setup and a Go gRPC/Connect server per database                              |
| [`dbEngine/mock`](dbEngine/mock)                                                                                                                           | testify mocks for unit tests                                                                     |
| [`generators/design`](generators/design)                                                                                                                   | DBML, Mermaid, Prisma and D2 designs → DDL per database (`cmd/design2ddl`)                       |
| [`generators/codegenapi`](generators/codegenapi)                                                                                                           | the code generation API (validation, generation, OpenAPI), framework-free                        |
| [`x402pay`](x402pay)                                                                                                                                       | x402 payments for that API: net/http and fasthttp; own Go module + server                        |

## Used by

- [httpgo](https://github.com/ruslanBik4/httpgo), a Go web server built on fasthttp.

## For AI agents

dbEngine is built to be read, used and extended by coding agents as well as people.

- **Claude Code plugin:** `/plugin marketplace add ruslanBik4/dbEngine`, then
  `/plugin install dbengine@dbengine`. Claude gets an MCP server (`design_to_ddl`, `preview`,
  `generate_code`, `read_schema`), skills for the database-first flow and the Go library, and
  `/dbengine:design2ddl`, `/dbengine:generate`, `/dbengine:schema`. Any other MCP client: run
  `cmd/dbengine-mcp`, or connect to `https://gomc.dev/api/codegen/mcp`. See
  [docs/claude-plugin.md](docs/claude-plugin.md).

- **Gemini CLI extension:** `gemini extensions install https://github.com/ruslanBik4/dbengine-gemini`
  gives Gemini the same server, skills and `/dbengine:*` commands. See
  [docs/gemini-extension.md](docs/gemini-extension.md).

- **Use it without installing anything:** `POST https://gomc.dev/api/codegen/v1/generate` turns
  `CREATE TABLE` statements — or a DBML, Mermaid, Prisma, D2, draw.io, PlantUML or OpenAPI design — into code for any of
  the
  languages above, paid per call in USDC with [x402](https://www.x402.org). Free: `POST /api/codegen/v1/preview` (what
  the generator reads from your
  DDL) and the [OpenAPI document](https://gomc.dev/openapi.json). See [docs/x402-service.md](docs/x402-service.md).
- **Go from a design to working code:** write the schema as DBML, a Mermaid `erDiagram`, Prisma or
  D2 — formats agents already produce — and `design2ddl` writes the DDL for the target database; then
  `generate_db` creates it and writes the code. See [docs/design-import.md](docs/design-import.md).
- **Work on it:** [AGENTS.md](AGENTS.md) has the project map, the build and test commands, the rules
  every change follows, and open tasks with clear acceptance checks. [llms.txt](llms.txt) is the short
  index of the documentation.

## Contributing

Issues and pull requests are welcome. Please read [CONTRIBUTING.md](CONTRIBUTING.md).
Changes are listed in [CHANGELOG.md](CHANGELOG.md).

## License

[GNU General Public License v3.0](LICENSE).
