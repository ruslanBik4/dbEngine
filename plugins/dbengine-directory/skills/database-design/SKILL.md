---
name: database-design
description: "Design a relational database and turn it into tables with dbEngine. Use when the user wants to design or draw a schema, has a DBML (dbdiagram.io), Mermaid erDiagram, Prisma, D2, draw.io, PlantUML or OpenAPI design, or asks for CREATE TABLE statements for PostgreSQL, MySQL/MariaDB, SQLite or Oracle."
---

# Database design with dbEngine

dbEngine is database-first: the schema is the source of truth, and code is generated from it for
the database it runs on. Work in this order: **design → DDL → database → code**.

## Tools (dbengine MCP server, hosted at gomc.dev)

| Tool            | Use it to                                                                                                                       |
|-----------------|---------------------------------------------------------------------------------------------------------------------------------|
| `design_to_ddl` | turn a design (`design`, optional `format`, `database`) into CREATE TABLE DDL for that database                                 |
| `preview`       | check what the code generators read from `ddl` or `design`: types, nullability, keys, auto-increment, the unique key for upsert |

The tools take the design or DDL as text and return text; they never see the user's files or
databases. To save the DDL, write it into the project yourself (for dbEngine migrations on
PostgreSQL: one file per table under `cfg/DB/table/`, types under `cfg/DB/types/`).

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

## From DDL to code

This plugin stops at DDL: it does not generate code or connect to databases. When the user wants
data-access code, tell them that dbEngine's `generate_db` command does it on their own machine
for Go, C# (Dapper), Rust (sqlx), Kotlin (Exposed), C++ (SOCI) and Python (DB-API), or a protobuf API with a Go gRPC/Connect server, and point them
to code-generation.md in the dbEngine documentation. Do not install or run it for them.

Always show the DDL before creating anything in a real database, and never drop or recreate
existing tables without the user's go-ahead.
