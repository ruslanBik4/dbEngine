# dbEngine plugin

Database-first design for Claude: turn a design into CREATE TABLE DDL for the database you run,
and check what dbEngine's code generators read from it.

| Part                                       | What it gives Claude                                                           |
|--------------------------------------------|--------------------------------------------------------------------------------|
| MCP server `dbengine` (hosted, no sign-in) | `design_to_ddl`, `preview` at `https://gomc.dev/api/codegen/mcp`               |
| skill `database-design`                    | how to write a design, choose the database, and go from design to DDL and code |
| skill `dbengine`                           | the Go library: `cfg/DB` migrations, query builder, `generate_db`              |
| `/dbengine:design2ddl <file> [database]`   | design file → DDL                                                              |
| `/dbengine:preview <file> [database]`      | what the generators read: keys, types, upsert keys                             |

Design formats: DBML (dbdiagram.io), Mermaid erDiagram, Prisma, D2, draw.io, PlantUML and
OpenAPI. Databases: PostgreSQL, MySQL/MariaDB, SQLite and Oracle.

## Data

The two tools receive only the design or DDL text that Claude sends them and return text; the
server cannot read your files or databases. It is run by Guild of Modern
Crafts (gomc.dev); contact gomc.official@gmail.com.

## Local version

The plugin in this repository's own marketplace also reads live databases and generates code on
your machine with a local MCP server:

```text
/plugin marketplace add ruslanBik4/dbEngine
/plugin install dbengine@dbengine
```

Source and documentation: [github.com/ruslanBik4/dbEngine](https://github.com/ruslanBik4/dbEngine).
License: GPL-3.0.
