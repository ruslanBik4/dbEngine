# dbEngine documentation

dbEngine is a schema-aware database toolkit for Go: a checked SQL builder and a
typed code generator for PostgreSQL, MySQL/MariaDB, SQLite and Oracle, and
declarative migrations from DDL files for PostgreSQL.

| Guide                                   |                                                                                            |
|-----------------------------------------|--------------------------------------------------------------------------------------------|
| [Getting started](getting-started.md)   | install, describe a table, open the database, first queries                                |
| [Databases](databases.md)               | PostgreSQL, MySQL/MariaDB, SQLite, Oracle: URLs, dialects, Go types, limits                |
| [Migrations](migrations.md)             | the `cfg/DB` folder and exactly what is changed automatically                              |
| [Query builder](query-builder.md)       | options, `Where` operators, argument types, raw SQL, errors                                |
| [Code generation](code-generation.md)   | `cmd/generate_db` and the generated API                                                    |
| [Other languages](other-languages.md)   | generated C# (Dapper), Rust (sqlx), Kotlin (Exposed), C++ (SOCI) and Python (DB-API) code  |
| [From a design](design-import.md)       | DBML, Mermaid erDiagram, Prisma, D2 → `CREATE TABLE` DDL for each database                 |
| [Claude plugin](claude-plugin.md)       | the dbengine Claude Code plugin and the MCP server: tools, install, hosted endpoint        |
| [Gemini extension](gemini-extension.md) | the same server, skills and commands as a Gemini CLI extension: install, settings          |
| [Desktop app](desktop-app.md)           | dbEngine codegen for Windows, macOS, Linux: build, release, store submissions              |
| [Paid codegen API](x402-service.md)     | `codegenapi` + `x402pay`: the generators as an x402 pay-per-call HTTP API, deploy, listing |
| [Configuration](configuration.md)       | `CfgDB`, connection options, environment variables                                         |
| [Importing data](importing-data.md)     | CSV `COPY`, bulk copy, Excel workbooks                                                     |
| [Troubleshooting](troubleshooting.md)   | common errors and log messages                                                             |

Runnable programs are in [examples](../examples), and the API reference is on
[pkg.go.dev](https://pkg.go.dev/github.com/ruslanBik4/dbEngine/dbEngine).
