---
title: "From a DBML diagram to typed data-access code in one call"
published: false
tags: database, sql, codegen, opensource
canonical_url: https://gomc.dev/codegen.html
---

You sketched the schema on dbdiagram.io. Now you need two boring things: the `CREATE TABLE`
statements for the database you actually run, and the model classes and repository code in
the language your service is written in. Usually that means typing the same schema three times
and keeping the copies in sync by hand.

[dbEngine](https://github.com/ruslanBik4/dbEngine) does it the other way round: **the schema is the
source of truth**, and everything else is generated from it.

## 1. Design → DDL

Start from any of the design formats people already use:

- **DBML** (dbdiagram.io)
- **Mermaid** `erDiagram`
- **Prisma** schema
- **D2** `sql_table` shapes

```dbml
Project shop { database_type: 'PostgreSQL' }

Table customers {
  id int [pk, increment]
  email varchar(120) [not null, unique]
  name text
}

Table orders {
  id bigint [pk, increment]
  customer_id int [not null, ref: > customers.id]
  total numeric(12,2) [not null, default: 0]
  created_at timestamptz [default: `now()`]
}
```

`design2ddl` turns it into DDL written for the database you name, with that database's
types: `serial` / `AUTO_INCREMENT` / rowid / identity keys, enums, arrays, defaults, comments,
indexes and foreign keys in dependency order:

```sh
go install github.com/ruslanBik4/dbEngine/cmd/design2ddl@latest
design2ddl -format dbml -driver postgres shop.dbml   # or mysql, sqlite, oracle, all
```

## 2. DDL → code, per database, per language

From the DDL (or straight from a live database) the generators write typed models and
data-access code using each language's native library, not a port of one API:

| Language | Library              |
|----------|----------------------|
| Go       | dbEngine             |
| C#       | Dapper               |
| Rust     | sqlx                 |
| Kotlin   | Exposed              |
| C++      | SOCI                 |
| Python   | dataclasses + DB-API |

The code follows the database it was read from: `RETURNING` and `ON CONFLICT` on PostgreSQL,
`ON DUPLICATE KEY UPDATE` and unsigned types on MySQL, `MERGE` and `RETURNING … INTO` on Oracle,
the rowid on SQLite. Every SQL statement sits in a public constant, so you can read and log it.

## 3. Three ways to run it

**Locally, free.** The whole toolkit is open source (GPL-3.0):

- the `dbengine-mcp` binary — an MCP server for Claude, Cursor, VS Code and other agents;
- a Claude Code plugin: `/plugin marketplace add ruslanBik4/dbEngine`;
- the dbEngine codegen desktop app for Windows, macOS and Linux.

**As a hosted API.** If you'd rather not install anything — say, in CI or from an AI agent —
there's a hosted endpoint at `https://gomc.dev/api/codegen/`:

- `POST /v1/preview` is free and shows how the generators read your tables;
- `POST /v1/generate` returns the source files as JSON for $0.10 per call, paid with
  [x402](https://x402.org) (USDC on Base). No sign-up and no API key: the agent pays per request.

```sh
curl -s https://gomc.dev/api/codegen/v1/preview \
  -H 'content-type: application/json' \
  -d '{"database":"postgres","ddl":"CREATE TABLE customers (id serial PRIMARY KEY, email varchar(120) NOT NULL UNIQUE);"}'
```

**From an AI agent over MCP.** `https://gomc.dev/api/codegen/mcp` is a Streamable HTTP MCP server with the
`design_to_ddl` and `preview` tools. Add it to your client and ask it to "turn this Mermaid
diagram into MySQL tables".

## Why not an ORM?

An ORM starts from classes and bends the database to fit them. dbEngine reads the database you
have — keys, unique indexes, enums, functions — and keeps each database's strengths instead of
using the lowest common denominator. There's no session, no change tracking and no hidden SQL.

Feedback and issues are welcome on [GitHub](https://github.com/ruslanBik4/dbEngine).
