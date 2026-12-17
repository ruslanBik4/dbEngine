---
description: Generate data-access code (C#, Rust, Kotlin, C++, Python) or a protobuf API with a Go gRPC/Connect server from a design, DDL or a live database
argument-hint: <csharp|rust|kotlin|cpp|python|grpc|connect> [design file | .sql file | database URL] [output folder]
---

Generate data-access code with the dbengine `generate_code` tool.

- Language: `$1` (csharp = Dapper, rust = sqlx, kotlin = Exposed, cpp = SOCI, python = DB-API;
  grpc or connect = `language: proto` with that `transport`: .proto files, buf setup and a Go server).
  For Go, run `go run github.com/ruslanBik4/dbEngine/cmd/generate_db` instead.
- Source `$2`: a `.dbml`, `.mmd`, `.md`, `.prisma` or `.d2` file is a `design`; a `.sql` or `.ddl`
  file is `ddl`; a URL is `database_url`. Without it, use `DATABASE_URL`, or ask.
- Output folder `$3`, passed as `dst_dir`; without it, pick the folder this project keeps such code
  in and say which one you chose.
- When the database is not clear from the source, ask for it.

Before generating, call `preview` with the same source and point out tables without a primary key (they get no
find/update/delete). Afterwards list the files written and show how to call one
repository from this project's code; for proto, show `make tools generate run` and one call with
`buf curl` or `grpcurl`.
