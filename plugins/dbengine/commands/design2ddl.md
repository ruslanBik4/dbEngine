---
description: Turn a DBML, Mermaid, Prisma, D2, draw.io, PlantUML or OpenAPI design into CREATE TABLE DDL for a database
argument-hint: <design file> [postgres|mysql|sqlite|oracle] [cfg/DB]
---

Turn the database design in `$1` into DDL with the dbengine `design_to_ddl` tool.

- Read the file `$1` (if it is a Markdown file, the tool reads its first mermaid block).
- Database: `$2` if given; otherwise the one the design names; otherwise ask whether it is
  PostgreSQL, MySQL/MariaDB, SQLite or Oracle.
- If `$3` is given and the database is PostgreSQL, pass it as `migrations_dir` so the dbEngine
  migration files are written there.

Show the DDL in a sql block, then list anything the conversion decided for the user: foreign keys
found from Mermaid relationships, junction tables made for many-to-many references, types mapped
differently on this database. Do not run the DDL against any database unless the user asks.
