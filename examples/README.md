# Examples

Each example is a small `main` package that works against a real PostgreSQL.
Start them with Docker from the repository root:

```sh
docker compose up -d                  # PostgreSQL
docker compose --profile all up -d    # plus MySQL, MariaDB and Oracle
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/dbengine?sslmode=disable"
```

`multidb` takes its own `-driver` and `-url`, and `codegen-sqlite` needs no server.

| Example                          | What it shows                                                                                                                        |
|----------------------------------|--------------------------------------------------------------------------------------------------------------------------------------|
| [quickstart](quickstart)         | Connect, sync `cfg/DB` DDL files, then Insert / Update / Upsert / Select / Delete with schema-checked column names.                  |
| [migrations](migrations)         | Declarative migrations: apply `v1/DB`, then the edited `v2/DB`, and watch columns, types, enums, views and indexes follow the files. |
| [codegen](codegen)               | Generate a typed Go package with `cmd/generate_db` and use its structs and function wrappers.                                        |
| [multidb](multidb)               | One program for MySQL/MariaDB, SQLite and Oracle: only the connection differs.                                                       |
| [codegen-sqlite](codegen-sqlite) | Generated typed package for SQLite; runs without any server.                                                                         |
| [design](design)                 | A dbdiagram.io design (DBML) turned into DDL for each database, then into a database and code.                                       |
| [languages](languages)           | The same shop in C# (Dapper), Rust (sqlx), Kotlin (Exposed), C++ (SOCI) and Python, generated from SQLite.                           |

Run an example from its own folder, because the DDL paths are relative:

```sh
cd examples/quickstart
go run .
```

The examples create their own tables in the database they connect to,
so point `DATABASE_URL` at a scratch database.
