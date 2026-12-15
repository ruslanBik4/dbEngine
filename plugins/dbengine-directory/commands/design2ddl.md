---
description: "Turn a DBML, Mermaid, Prisma, D2, draw.io, PlantUML or OpenAPI design into CREATE TABLE DDL for a database"
argument-hint: "<design file> [postgres|mysql|sqlite|oracle]"
---

Turn the database design in `$1` into DDL with the dbengine `design_to_ddl` tool.

- Read the file `$1` and pass its text as `design` (for a Markdown file, its first mermaid block).
- Database: `$2` if given; otherwise the one the design names; otherwise ask whether it is
  PostgreSQL, MySQL/MariaDB, SQLite or Oracle.

Show the DDL in a sql block, then list anything the conversion decided for the user: foreign keys
found from Mermaid relationships, junction tables made for many-to-many references, types mapped
differently on this database. Offer to save it in the project. Do not run the DDL against any
database unless the user asks.
