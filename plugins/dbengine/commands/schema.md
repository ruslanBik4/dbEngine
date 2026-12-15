---
description: Read and explain the tables of a live database
argument-hint: "[database URL] [table ...]"
---

Read the schema with the dbengine `read_schema` tool: `database_url` is `$1` (or `DATABASE_URL`
from the environment when omitted), and the remaining arguments are the tables to show.

Summarize the tables: primary keys, references between tables (from column names such as
`<table>_id`), unique keys usable for upsert, auto-increment columns, and anything that would hurt
generated code (tables without a primary key, columns with types the generators read as text).
Offer to draw it as a DBML design, which the user can open on dbdiagram.io.
