---
name: dbengine
description: Use the dbEngine Go library (github.com/ruslanBik4/dbEngine) — declarative DDL migrations in cfg/DB, the schema-checked query builder, Insert/Upsert/Select on PostgreSQL, MySQL/MariaDB, SQLite and Oracle, and Go code generation with cmd/generate_db. Use when a Go project imports dbEngine or the user asks to add a table, a migration or a query with it.
---

# dbEngine in Go projects

dbEngine is **not an ORM**: it reads the live schema and checks every column name against it.
There are no entity annotations, sessions or lazy loading — do not add them.

## Connect

```go
cfg := dbEngine.CfgDB{
	Url:       os.Getenv("DATABASE_URL"),
	GetSchema: &struct{}{},      // read tables, types and functions
	PathCfg:   new("cfg/DB"),    // PostgreSQL: apply the DDL files first (Go 1.26+ new(value))
}
ctx = context.WithValue(ctx, dbEngine.DB_SETTING, cfg)
db, err := dbEngine.NewDB(ctx, psql.NewConn(nil, nil, nil))
// mysql.NewConn() with mysql://user:pass@host:3306/db, sqlite.NewConn() with file:app.db,
// oracle.NewConn() with oracle://user:pass@host:1521/service
```

## Schema changes (PostgreSQL): edit DDL files, never write ALTER migrations

```
cfg/DB/types/<type>.ddl     CREATE TYPE ... AS ENUM (...)
cfg/DB/table/<table>.ddl    CREATE TABLE <table> (...); then indexes, COMMENT ON, seed INSERTs
cfg/DB/view/<view>.ddl      views are recreated after tables
cfg/DB/func/*.ddl           functions
```

The file name is the table name. On start, `NewDB` compares each file with the live table and adds
columns, changes types, defaults and NOT NULL, creates indexes and constraints. To change a column,
edit its line in the `CREATE TABLE`. Columns are never dropped automatically, and array → scalar
type changes are refused (`ErrArrayToScalar`): write those by hand with the user.

A design (DBML, Mermaid, Prisma, D2) becomes these files with the `design_to_ddl` tool and
`migrations_dir: "cfg/DB"`, or `design2ddl -migrations cfg/DB design.dbml`.

## Queries

```go
users := db.Tables["users"]
id, err := users.Insert(ctx, dbEngine.Columns("name", "email"), dbEngine.Values("Ann", "ann@example.com"))
_, err = users.Upsert(ctx, dbEngine.Columns("name", "email"), dbEngine.Values("Ann S", "ann@example.com"))
err = users.SelectAndRunEach(ctx, func(values []any, cols []dbEngine.Column) error { ...; return nil },
	dbEngine.ColumnsForSelect("id", "name"),
	dbEngine.WhereForSelect(">=age", "~email"), // operator prefixes: >= <= > < <> ~ (regex) ...
	dbEngine.ArgsForSelect(18, "@example.com$"),
	dbEngine.OrderBy("name"), dbEngine.FetchOnlyRows(50))
```

Upsert finds the conflict target itself (primary key or first unique index) and writes
`ON CONFLICT`, `ON DUPLICATE KEY UPDATE` or `MERGE` for the database.

## Typed Go code

```sh
go run github.com/ruslanBik4/dbEngine/cmd/generate_db -db_url "$DATABASE_URL" -src_path cfg -dst_path ./db
# -driver mysql|sqlite|oracle; -lang csharp|rust|kotlin|cpp|python for other languages;
# -lang proto -transport grpc|connect for .proto services + a Go server (docs/protobuf.md)
```

It applies `cfg/DB` first (PostgreSQL), then writes a struct per table and, on PostgreSQL, a method
per function. Generated files say `DO NOT EDIT`: change the DDL and generate again.

Docs: https://github.com/ruslanBik4/dbEngine/tree/master/docs — migrations.md, query-builder.md,
databases.md, code-generation.md, design-import.md.
