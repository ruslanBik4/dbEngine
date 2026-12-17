# Gemini CLI extension

[plugins/dbengine-gemini](../plugins/dbengine-gemini) is the [Claude plugin](claude-plugin.md) for
[Gemini CLI](https://github.com/google-gemini/gemini-cli): the same MCP server, skills and commands,
in the Gemini extension format.

> "Design a schema for a small shop in DBML, give me the MySQL DDL and Python code for it."

## Install

The extension is published to its own repository,
[ruslanBik4/dbengine-gemini](https://github.com/ruslanBik4/dbengine-gemini), because Gemini CLI and its
extension gallery read `gemini-extension.json` at the root of a repository:

```sh
gemini extensions install https://github.com/ruslanBik4/dbengine-gemini   # `gemini extensions update dbengine` later
gemini extensions link ./plugins/dbengine-gemini                          # from a clone of dbEngine, for working on it
```

| Part                                              | What it gives Gemini                                                               |
|---------------------------------------------------|------------------------------------------------------------------------------------|
| MCP server `dbengine`                             | the [tools](claude-plugin.md#tools), running on your machine                       |
| skill `database-design`                           | how to write a design, which database decides what, design → DDL → database → code |
| skill `dbengine`                                  | the Go library: `cfg/DB` migrations, the query builder, `generate_db`              |
| `GEMINI.md`                                       | a short overview of the tools, loaded in every session                             |
| `/dbengine:design2ddl <file> [database] [cfg/DB]` | a design file to DDL, and to migration files                                       |
| `/dbengine:generate <language> [source] [folder]` | code from a design, DDL or a database URL                                          |
| `/dbengine:schema [url] [tables]`                 | read and explain a live database                                                   |

## Settings

Gemini CLI gives extensions only safe variables such as `HOME` and `PATH`, not your whole shell
environment. The two variables the server uses are extension settings, asked for at install time (both optional) and
changed with `gemini extensions config dbengine`:

| Setting        | Meaning                                                                                         |
|----------------|-------------------------------------------------------------------------------------------------|
| `DATABASE_URL` | the database `preview`, `generate_code` and `read_schema` use when given no source; kept secret |
| `DBENGINE_MCP` | a `dbengine-mcp` binary of your own instead of the release download                             |

The server may write files only inside the workspace (`-root ${workspacePath}`).

## Where the server binary comes from

`scripts/dbengine-mcp.sh` works like the Claude plugin's: `$DBENGINE_MCP`, then a copy downloaded
before (in `$XDG_CACHE_HOME/dbengine-mcp`, by default `~/.cache/dbengine-mcp`), then the
`dbengine-mcp_<os>_<arch>` asset of the release, accepted only when its SHA-256 matches
`SHA256SUMS`, then `go install` (Go 1.27+). If Gemini CLI stops waiting during the first build,
restart it once the build is done. On Windows the script needs `sh` (Git Bash); or set
`DBENGINE_MCP` to `dbengine-mcp.exe`.

## Releasing

`make patch` (and `minor`, `release`) bump `"version"` in `gemini-extension.json` and `VERSION` in
its `scripts/dbengine-mcp.sh` together with the Claude plugin; the release workflow builds the
binaries both download.

Then `scripts/publish-gemini.sh` copies `plugins/dbengine-gemini` (with `LICENSE`) to the root of
`ruslanBik4/dbengine-gemini`, commits, tags it with the same version and pushes (`DRY_RUN=1` only builds the tree into
`.gemini-build`). The repository has the topic
`gemini-cli-extension`; the [extension gallery](https://geminicli.com/extensions/browse/) indexes
tagged repositories with it daily, with no submission.
