# Code generation

`cmd/generate_db` reads the database schema and writes a Go package with a
typed struct per table and, for PostgreSQL, a method per PL/pgSQL function.
It works with every [supported database](databases.md); each one gets its own
flavour of generated code. The output is
gofmt-formatted and marked `// Code generated ... DO NOT EDIT.`

Starting from a diagram instead of a database? [From a design](design-import.md) turns
DBML, Mermaid, Prisma, D2, draw.io, PlantUML or OpenAPI into the DDL first.

## Run

```sh
go run github.com/ruslanBik4/dbEngine/cmd/generate_db \
    -db_url "postgres://postgres:postgres@localhost:5432/app?sslmode=disable" \
    -src_path cfg \
    -dst_path ./db
```

| Flag         | Default                    | Meaning                                                                                        |
|--------------|----------------------------|------------------------------------------------------------------------------------------------|
| `-driver`    | `postgres`                 | `postgres`, `mysql` (also MariaDB), `sqlite` or `oracle`                                       |
| `-lang`      | `go`                       | `go`, `csharp`, `rust`, `kotlin`, `cpp` or `python`, see [Other languages](other-languages.md) |
| `-package`   | last folder of `-dst_path` | namespace/package of C#, Kotlin and C++ code                                                   |
| `-db_url`    | `$DATABASE_URL`            | connection string; for postgres empty uses the `PG*` variables                                 |
| `-src_path`  | `cfg`                      | folder with `creator.yaml` and the `DB` folder of DDL files                                    |
| `-dst_path`  | `./db`                     | output folder (overrides `dst` from `creator.yaml`)                                            |
| `-read_only` | `false`                    | only print tables, columns and routines: no migrations, no files                               |

For PostgreSQL, if `<src_path>/DB` exists, its DDL files are applied first,
exactly as `dbEngine.NewDB` does (see [Migrations](migrations.md)). The code
always matches the migrated schema. Other databases are only read.

A `go:generate` line keeps it next to your code. Put it outside the output
folder, because every `*.go` file in `dst_path` is replaced:

```go
// main.go, next to cfg/ and db/
//go:generate go run github.com/ruslanBik4/dbEngine/cmd/generate_db -src_path cfg -dst_path ./db
package main
```

## creator.yaml

Optional, in `<src_path>/creator.yaml`:

```yaml
dst: ./db          # output folder; its *.go files are deleted and written again
excluded:          # regular expressions of tables and functions to skip
  - ^tmp_
  - _old$
```

## What is generated

`database.go`

| Symbol                                                         |                                                                                                                                              |
|----------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------|
| `type Database struct{ *dbEngine.DB; CreateAt time.Time }`     | the database with its schema                                                                                                                 |
| `NewDatabase(ctx, noticeHandler, channelHandler, channels...)` | opens it with the settings in `ctx` (`dbEngine.DB_SETTING`) and registers the schema's enum and composite types with pgx on every connection |
| `(*Database).New<Table>(ctx)`                                  | a typed table object                                                                                                                         |
| `(*Database).<Func>(ctx, params...)`                           | calls a function and returns the first row                                                                                                   |
| `(*Database).<Func>Each(ctx, each, params...)`                 | calls `each` for every row                                                                                                                   |
| `(*Database).<Func>All(ctx, params...)`                        | returns all rows as a slice                                                                                                                  |
| `<Func>RowScanner`                                             | the result row type of a set-returning function                                                                                              |

Only functions written in PL/pgSQL are generated. Parameter and result types
follow the Postgres types: `int4` → `int32`, nullable `int4` → `sql.NullInt32`,
`varchar[]` → `[]string`, `timestamptz` → `pgtype.Timestamptz`, enums and
composite types → generated Go types.

`<table>.go`

| Symbol                                                           |                                                                       |
|------------------------------------------------------------------|-----------------------------------------------------------------------|
| `type <Table> struct{ *psql.Table; Record *<Table>Fields; ... }` | table object; all `psql.Table` methods are available                  |
| `type <Table>Fields struct`                                      | one field per column, with `json` tags                                |
| `(*<Table>).SelectAll(ctx, opts...)`                             | `[]*<Table>Fields`                                                    |
| `(*<Table>).SelectSelfScanEach(ctx, each, opts...)`              | callback with each record                                             |
| `(*<Table>).Insert / Update / Upsert(ctx, opts...)`              | without options they write `Record` (every column except serial ones) |
| `InitPoolCopy`, `AddToPoolCopy`, `FlashPoolAndReset`             | batched `COPY` of many records                                        |
| `<Table>PsqlType`                                                | encoder for the table's row type, for functions that take a row       |

## Usage

```go
database, err := db.NewDatabase(ctx, nil, nil)
if err != nil {
	return err
}

users, err := database.NewUsers(ctx)
if err != nil {
	return err
}

users.Record = db.NewUsersFields()
users.Record.Name = "Ann"
users.Record.Email = "ann@example.com"
id, err := users.Insert(ctx)

adults, err := users.SelectAll(ctx,
	dbEngine.WhereForSelect(">=age"),
	dbEngine.ArgsForSelect(18),
	dbEngine.OrderBy("name"))

err = database.UsersOlderThanEach(ctx, func(r *db.UsersOlderThanRowScanner) error {
	fmt.Println(r.Id, r.Name, r.Age)
	return nil
}, 18)
```

[examples/codegen](../examples/codegen) is a complete program, and its `db`
folder is real generator output.

## MySQL, MariaDB, SQLite and Oracle

```sh
go run github.com/ruslanBik4/dbEngine/cmd/generate_db -driver sqlite -db_url file:shop.db -src_path . -dst_path ./db
```

The generated package has the same shape: `NewDatabase(ctx)` (it opens the
database with `mysql.NewConn()`, `sqlite.NewConn()` or `oracle.NewConn()`),
`(*Database).New<Table>(ctx)`, and per table `<Table>` (embeds
`*sqldb.Table`), `<Table>Fields`, `SelectAll`, `SelectSelfScanEach`,
`Insert`, `Upsert` and `Update`. Without options `Insert` and `Upsert` write
`Record`, and `Update` saves `Record` by its primary key.

```go
database, err := db.NewDatabase(ctx)
orders, err := database.NewOrders(ctx)

orders.Record = db.NewOrdersFields()
orders.Record.CustomerId = 1
orders.Record.Total = 145.00
orders.Record.Note = sql.NullString{String: "gift wrap", Valid: true}
id, err := orders.Insert(ctx)

big, err := orders.SelectAll(ctx, dbEngine.Where(">total"), dbEngine.Args(100))
```

Fields use plain Go types, and `sql.Null*` types for nullable columns (see the
type table in [Databases](databases.md#go-types-of-columns)). Stored functions
are not generated for these databases. [examples/codegen-sqlite](../examples/codegen-sqlite)
is a complete program; it needs no server.

## Templates

The generator is in `generators/go`. Its templates are
[quicktemplate](https://github.com/valyala/quicktemplate) files in
`generators/go/tpl/*.qtpl` (PostgreSQL); the templates of the other databases are
in `generators/go/sqldb.go`. After editing the `.qtpl` files, run:

```sh
go generate ./generators/...
```
