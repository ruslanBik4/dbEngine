# Claude plugin and MCP server

dbEngine comes as a plugin for [Claude Code](https://code.claude.com) and as an
[MCP](https://modelcontextprotocol.io) server that any MCP client can use. Claude can then go from
a database design to tables and data-access code in one conversation:

> "Design a schema for a small shop in DBML, give me the MySQL DDL and Python code for it."

## Install the plugin

```text
/plugin marketplace add ruslanBik4/dbEngine
/plugin install dbengine@dbengine
```

The marketplace is this repository ([.claude-plugin/marketplace.json](../.claude-plugin/marketplace.json));
the plugin is [plugins/dbengine](../plugins/dbengine).

| Part                                              | What it gives Claude                                                               |
|---------------------------------------------------|------------------------------------------------------------------------------------|
| MCP server `dbengine`                             | the tools below, running on your machine                                           |
| skill `database-design`                           | how to write a design, which database decides what, design → DDL → database → code |
| skill `dbengine`                                  | the Go library: `cfg/DB` migrations, the query builder, `generate_db`              |
| `/dbengine:design2ddl <file> [database] [cfg/DB]` | a design file to DDL, and to migration files                                       |
| `/dbengine:generate <language> [source] [folder]` | code from a design, DDL or a database URL                                          |
| `/dbengine:schema [url] [tables]`                 | read and explain a live database                                                   |

### Where the server binary comes from

The plugin starts `scripts/dbengine-mcp.sh`, which runs, in this order:

1. `$DBENGINE_MCP`, when you set it to a binary of your own;
2. the copy it downloaded before for this plugin version (in the plugin's data folder);
3. `dbengine-mcp_<os>_<arch>` from the GitHub release of that version, accepted only when its
   SHA-256 matches the release's `SHA256SUMS`;
4. `go install github.com/ruslanBik4/dbEngine/cmd/dbengine-mcp@<version>` (Go 1.27+). The first build
   takes about a minute; if Claude Code stops waiting, open `/mcp` and choose **Reconnect**.

On Windows the script needs Git Bash, which Claude Code uses anyway; or set `DBENGINE_MCP` to
`dbengine-mcp.exe`.

## Tools

| Tool            | Arguments                                                                                                                    | Result                                                                                                                                                                                  |
|-----------------|------------------------------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `design_to_ddl` | `design`, `format` (dbml, mermaid, prisma, d2, drawio, plantuml, openapi; found from the text), `database`, `migrations_dir` | `CREATE TABLE` DDL for the database ([how designs are read](design-import.md)); with `migrations_dir` also `types/*.ddl` and `table/*.ddl` for [migrations](migrations.md) (PostgreSQL) |
| `preview`       | `ddl`, `design` or `database_url`; `database`                                                                                | tables as the generators read them: types, nullability, keys, auto-increment, upsert key                                                                                                |
| `generate_code` | `language` (csharp, rust, kotlin, cpp, python, proto), `package`, `transport` and `module` (proto), one source as above, `dst_dir`                                    | the files in the answer, or written to `dst_dir` with only their paths in the answer ([other languages](other-languages.md))                                                            |
| `read_schema`   | `database_url`, `database`, `tables`                                                                                         | the tables of a live PostgreSQL, MySQL/MariaDB, SQLite or Oracle database                                                                                                               |

- Without a source, `preview`, `generate_code` and `read_schema` use `DATABASE_URL` from the
  environment Claude Code was started in.
- Files are written only inside the project folder (`CLAUDE_PROJECT_DIR`): a path that leaves it
  is refused. Passwords in database URLs are hidden in error messages.
- Go code is not a tool: it needs the live database, so Claude runs `cmd/generate_db`, as the
  `dbengine` skill explains.

## The server without the plugin

```sh
go install github.com/ruslanBik4/dbEngine/cmd/dbengine-mcp@latest
claude mcp add dbengine -- dbengine-mcp            # Claude Code
dbengine-mcp -http 127.0.0.1:8765                  # Streamable HTTP for other clients
```

Flags: `-root` (the folder tools may write into), `-read_only` (never write files), `-no_db` (no
`read_schema`, no `database_url`), `-version`. For Claude Desktop or another client, the stdio
command is `dbengine-mcp`.

## Hosted, nothing to install

`https://gomc.dev/api/codegen/mcp` is the same server over Streamable HTTP with `design_to_ddl`
and `preview`, free. Add it in claude.ai under **Settings → Connectors → Add custom connector**,
or in Claude Code:

```sh
claude mcp add --transport http dbengine-hosted https://gomc.dev/api/codegen/mcp
```

Code generation there is the paid [x402 API](x402-service.md), so the hosted server has no
`generate_code`; its instructions tell the model where it is. The standalone `x402-server` serves
the same endpoint at `/mcp`. The design you send is used for the answer only and not stored.

## Library

[`mcpserver`](../mcpserver) is the server without transports tied to it: `Handle` answers one
JSON-RPC message, `ServeStdio` and `ServeHTTP` are the transports, and `Options` choose the tools (`ReadSchema` for live
databases, `Root` for writing files, `NoGenerate` for a public server).

```go
srv := mcpserver.New(mcpserver.Options{Version: "1.0", Root: projectDir, ReadSchema: myReader})
http.Handle("/mcp", srv)
```

## gozaurus backend generator plugin

The same marketplace has a second plugin, [plugins/gozaurus-backend](../plugins/gozaurus-backend),
for the gozaurus backend generator at gomc.dev. It turns a design (the formats above, PostgreSQL
DDL or an Excel workbook) into a Go backend on httpgo: a REST API, passkey sign-in, admin pages,
PostgreSQL and Docker. You get it as a zip or hosted at `<name>.gomc.dev`.

```text
/plugin install gozaurus-backend@dbengine
```

- It connects to the hosted MCP server `https://gomc.dev/api/backend/mcp` (`backend_preview`,
  free).
- Its skill and commands (`preview`, `source`, `deploy`, `manage`) write the request and show
  the price. The paid call is a command the user runs with
  [`x402-call`](../x402pay/cmd/x402-call), which accepts `-o` for the whole answer, `-max` for
  prices above the SDK's $1 limit, and `-H` for the manage token of a deploy.
- Claude never handles the wallet key.

## Releasing a plugin version

1. Bump `"version"` in `plugins/dbengine/.claude-plugin/plugin.json` and `VERSION` in
   `plugins/dbengine/scripts/dbengine-mcp.sh` to the next tag.
2. Tag the commit (`git tag v1.2.34 && git push --tags`). The `release dbengine-mcp` workflow
   builds the six binaries, smoke-tests one and attaches them with `SHA256SUMS` to the release.
3. Users get the new version with `/plugin marketplace update dbengine`.

`claude plugin validate plugins/dbengine` and `claude plugin validate .` check the plugin and the
marketplace.
