---
name: database-design
description: Design a relational database and turn it into tables and code with dbEngine. Use when the user wants to design or draw a schema, has a DBML (dbdiagram.io), Mermaid erDiagram, Prisma or D2 diagram, asks for CREATE TABLE statements for PostgreSQL, MySQL/MariaDB, SQLite or Oracle, or wants models and repositories generated from a design, DDL or a live database.
---

# Database design with dbEngine

dbEngine is database-first: the schema is the source of truth, and code is generated from it for
the database it runs on. Work in this order: **design → DDL → database → code**.

## Tools (dbengine MCP server)

| Tool            | Use it to                                                                                                                                                            |
|-----------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `design_to_ddl` | turn a design (`design`, optional `format`, `database`) into CREATE TABLE DDL; `migrations_dir: "cfg/DB"` also writes PostgreSQL files for dbEngine migrations       |
| `preview`       | check what the generators read from `ddl`, `design` or `database_url`: types, nullability, keys, auto-increment, the unique key used for upsert                      |
| `generate_code` | write C# (Dapper), Rust (sqlx), Kotlin (Exposed), C++ (SOCI) or Python (DB-API) code, or `proto`: a protobuf API with a Go gRPC/Connect server (`transport`); `dst_dir` writes into the project, otherwise the files come back in the answer |
| `read_schema`   | read the tables of a live database (`database_url`, or `DATABASE_URL` from the environment)                                                                          |

If the tools are not available, the same steps run from a shell:
`go run github.com/ruslanBik4/dbEngine/cmd/design2ddl -driver <db> design.dbml` and
`go run github.com/ruslanBik4/dbEngine/cmd/generate_db -lang <language> ...`.

## Writing a design

Prefer **DBML** when you write the design yourself: it says everything the DDL needs (keys,
increment, defaults, notes, indexes, references with actions, enums) and pastes into
dbdiagram.io so the user can see the diagram. Keep the user's format when they bring one.

```dbml
Project shop { database_type: 'PostgreSQL' }

Enum order_status { new  paid  shipped }

Table customers {
  id int [pk, increment]
  email varchar(255) [not null, unique]
  created_at timestamptz [not null, default: `now()`]
}

Table orders {
  id bigint [pk, increment]
  customer_id int [not null, ref: > customers.id]
  status order_status [not null, default: 'new']
  total decimal(12,2) [not null, default: 0]
  indexes { (customer_id, status) }
}
Ref: orders.customer_id > customers.id [delete: cascade]   // or inline ref
```

Good designs for dbEngine:

- Give every table a primary key: generated repositories need it for find, update and delete.
- Mark a natural unique key (`email`, `sku`) `unique`: upsert uses it as the conflict target.
- Use `decimal(p,s)` for money, `timestamptz` for moments in time, enums for small fixed sets.
- Name tables and columns in snake_case; avoid reserved words (`user`, `order`, `group`) — they
  work, but every query has to quote them.

Mermaid has no column-level references: the foreign key is found from the relationship (`<parent>_id` on the "many"
side, added when missing). Say so to the user when you use Mermaid.

## Choosing the database

Ask which database the user runs when it matters and is not clear: the same design becomes
`serial` on PostgreSQL, `AUTO_INCREMENT` on MySQL, the rowid on SQLite and an identity column on
Oracle; enums become `CREATE TYPE`, `ENUM(...)` or `CHECK`. Generate DDL for that database only.

## Typical flows

1. **New project, PostgreSQL, Go:** write the DBML, `design_to_ddl` with `migrations_dir: "cfg/DB"`,
   then use the `dbengine` skill: `dbEngine.NewDB` with `PathCfg` creates and keeps the tables in sync.
2. **Any database, another language:** `design_to_ddl` → show the DDL → user applies it (or you run
   it with their client) → `generate_code` with `database_url` or the same `design`.
3. **Existing database:** `read_schema` to understand it, then `generate_code` with `database_url`.

Always show the DDL before creating anything in a real database, and never drop or recreate
existing tables without the user's go-ahead.
