# dbengine extension for Gemini CLI

dbEngine as a [Gemini CLI](https://github.com/google-gemini/gemini-cli) extension: an MCP server
with tools and two skills that teach Gemini the database-first flow — design → DDL → database → code.

```sh
gemini extensions install https://github.com/ruslanBik4/dbengine-gemini
```

| Part                                              | What it gives Gemini                                                   |
|---------------------------------------------------|------------------------------------------------------------------------|
| MCP server `dbengine`                             | `design_to_ddl`, `preview`, `generate_code`, `read_schema`             |
| skill `database-design`                           | how to write a design, choose the database, and go from design to code |
| skill `dbengine`                                  | the Go library: `cfg/DB` migrations, query builder, `generate_db`      |
| `GEMINI.md`                                       | a short overview of the tools, loaded in every session                 |
| `/dbengine:design2ddl <file> [database] [cfg/DB]` | design file → DDL (and migration files)                                |
| `/dbengine:generate <language> [source] [folder]` | code from a design, DDL or a database URL                              |
| `/dbengine:schema [url] [tables]`                 | read and explain a live database                                       |

The server binary comes from the GitHub release of this extension's version (checked with
`SHA256SUMS`); without a release asset for your system it is built with `go install` (Go 1.27+).
It writes files only inside the workspace Gemini CLI was started in.

Gemini CLI does not pass your shell environment to extensions, so `DATABASE_URL` (the database the
tools read when given no source) and `DBENGINE_MCP` (a binary of your own) are extension settings:
the install asks for them, and `gemini extensions config dbengine` changes them later.

Guide: [docs/gemini-extension.md](../../docs/gemini-extension.md).
