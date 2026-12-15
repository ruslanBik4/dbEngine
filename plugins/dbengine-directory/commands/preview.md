---
description: "Check what dbEngine's code generators read from a design or DDL file"
argument-hint: "<design or .sql file> [postgres|mysql|sqlite|oracle]"
---

Read the file `$1` and call the dbengine `preview` tool: a `.sql` or `.ddl` file is `ddl`, any
other design file is `design`; the database is `$2` if given.

Summarize the tables: primary keys, references, unique keys usable for upsert, auto-increment
columns, and anything that would hurt generated code (tables without a primary key get no
find/update/delete; columns whose type is read as text).
