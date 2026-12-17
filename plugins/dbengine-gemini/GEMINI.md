# dbEngine extension

dbEngine is database-first and **not an ORM**: the schema is the source of truth, and code is
generated for the database it runs on. Work in this order: **design → DDL → database → code**.

The `dbengine` MCP server gives these tools:

| Tool            | Use it to                                                                                                    |
|-----------------|--------------------------------------------------------------------------------------------------------------|
| `design_to_ddl` | turn a DBML, Mermaid, Prisma, D2, draw.io, PlantUML or OpenAPI design into CREATE TABLE DDL for one database |
| `preview`       | check what the generators read from `ddl`, `design` or `database_url`: types, keys, the upsert key           |
| `generate_code` | write C# (Dapper), Rust (sqlx), Kotlin (Exposed), C++ (SOCI) or Python (DB-API) data-access code, or a protobuf API with a Go gRPC/Connect server (`proto`) |
| `read_schema`   | read the tables of a live PostgreSQL, MySQL/MariaDB, SQLite or Oracle database                               |

- The skill `database-design` explains how to write a design and go from it to DDL and code; the
  skill `dbengine` explains the Go library (`cfg/DB` migrations, the query builder, `generate_db`).
- Go code is not a tool: run `go run github.com/ruslanBik4/dbEngine/cmd/generate_db`.
- Always show the DDL before creating anything in a real database, and never drop or recreate
  existing tables without the user's go-ahead.
