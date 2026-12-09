# Show HN

**Title** (80 chars max):

Show HN: dbEngine – DBML, Prisma or Mermaid schema to DDL and typed code

**URL:** https://github.com/ruslanBik4/dbEngine

**Text** (first comment, posted by you right after submitting):

Hi HN, I'm Ruslan. dbEngine started as a database-first toolkit for Go: it reads a live
PostgreSQL/MySQL/SQLite/Oracle schema (or just CREATE TABLE files kept in git) and gives you a
schema-checked query builder and declarative migrations, with no numbered migration files.

Over time it grew code generators, and now it also takes a design as input. You can write the schema in
DBML (dbdiagram.io), a Mermaid erDiagram, a Prisma schema or D2, and get:

- CREATE TABLE statements for the database you name, with its own types (serial vs
  AUTO_INCREMENT vs identity, enums, arrays, FKs in dependency order);
- typed models and data access in Go, C# (Dapper), Rust (sqlx), Kotlin (Exposed),
  C++ (SOCI) and Python (dataclasses + DB-API), using RETURNING / ON CONFLICT / MERGE / etc.
  depending on the database. The SQL stays in plain constants you can read.

Ways to try it:

- CLI: `go install github.com/ruslanBik4/dbEngine/cmd/design2ddl@latest`
- An MCP server (`cmd/dbengine-mcp`) and a Claude Code plugin, so an agent can turn a diagram into
  tables and code
- A small desktop app (Wails) for Windows, macOS and Linux

Everything above is open source and runs locally for free. I also run a hosted endpoint at
gomc.dev that agents can pay per call with x402 (USDC, $0.10) and that needs no account. It's mostly an
experiment in machine-payable APIs; the free /v1/preview endpoint works without paying.

I'd love feedback on the generated code for languages I use less (Kotlin and C++ especially) and on
design-format edge cases that break the parser.
