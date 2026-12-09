# dbengine plugin for Claude Code

dbEngine as a Claude Code plugin: an MCP server with tools and two skills that teach Claude the
database-first flow — design → DDL → database → code.

```text
/plugin marketplace add ruslanBik4/dbEngine
/plugin install dbengine@dbengine
```

| Part                                              | What it gives Claude                                                   |
|---------------------------------------------------|------------------------------------------------------------------------|
| MCP server `dbengine`                             | `design_to_ddl`, `preview`, `generate_code`, `read_schema`             |
| skill `database-design`                           | how to write a design, choose the database, and go from design to code |
| skill `dbengine`                                  | the Go library: `cfg/DB` migrations, query builder, `generate_db`      |
| `/dbengine:design2ddl <file> [database] [cfg/DB]` | design file → DDL (and migration files)                                |
| `/dbengine:generate <language> [source] [folder]` | code from a design, DDL or a database URL                              |
| `/dbengine:schema [url] [tables]`                 | read and explain a live database                                       |

The server binary comes from the GitHub release of this plugin's version (checked with
`SHA256SUMS`); without a release asset for your system it is built with `go install` (Go 1.27+).
To use your own build: `DBENGINE_MCP=/path/to/dbengine-mcp`. It writes files only inside the
project, and reads `DATABASE_URL` when a tool is given no source.

Guide: [docs/claude-plugin.md](../../docs/claude-plugin.md).
