---
description: "Check what the gozaurus backend generator makes of a design, DDL or Excel file (free)"
argument-hint: "<design, .sql or .xlsx file> [name]"
---

Make the request of the backend generator for `$1` (see the backend-generator skill):

- a `.sql` or `.ddl` file is `ddl`;
- an `.xlsx` or `.xls` file is `xlsx`, encoded with `base64 < "$1" | tr -d '\n'`;
- any other file is `design` (for a Markdown file, its first mermaid block);
- `name` is `$2` if given, else the file name in lower case with `-` for other characters.

Call the `backend_preview` tool with it. Show the tables and the endpoints. Show what would
surprise the user: tables merged into the base tables, statements left out, workbook warnings.
Show the price of the source and of a deploy from the tool's instructions. Fix nothing yourself
unless the user asks; offer `/gozaurus-backend:source` or `/gozaurus-backend:deploy` next.
