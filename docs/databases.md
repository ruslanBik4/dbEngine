# Databases

dbEngine works with PostgreSQL, MySQL/MariaDB, SQLite and Oracle. Every
database has its own package that implements the same `dbEngine` interfaces,
so tables, the query builder and the code generator work the same way on all
of them:

```go
db, err := dbEngine.NewDB(ctx, psql.NewConn(nil, nil, nil)) // PostgreSQL
db, err := dbEngine.NewDB(ctx, mysql.NewConn())             // MySQL, MariaDB
db, err := dbEngine.NewDB(ctx, sqlite.NewConn())            // SQLite
db, err := dbEngine.NewDB(ctx, oracle.NewConn())            // Oracle

users := db.Tables["users"]
id, err := users.Insert(ctx, dbEngine.Columns("name", "email"), dbEngine.Values("Ann", "ann@example.com"))
```

| Package           | Database       | Go driver                                                       | `CfgDB.Url`                                      | Tested in CI          |
|-------------------|----------------|-----------------------------------------------------------------|--------------------------------------------------|-----------------------|
| `dbEngine/psql`   | PostgreSQL     | [pgx v5](https://github.com/jackc/pgx)                          | `postgres://user:pass@host:5432/db`              | 16, 17, 18            |
| `dbEngine/mysql`  | MySQL, MariaDB | [go-sql-driver/mysql](https://github.com/go-sql-driver/mysql)   | `mysql://user:pass@host:3306/db` or a driver DSN | MySQL 8.4, MariaDB 11 |
| `dbEngine/sqlite` | SQLite         | [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) (pure Go) | `file:app.db`, `:memory:`                        | bundled 3.x           |
| `dbEngine/oracle` | Oracle 12c+    | [go-ora](https://github.com/sijms/go-ora) (pure Go)             | `oracle://user:pass@host:1521/service`           | Oracle 23ai Free      |

None of the drivers needs CGO or a client library.

## What is the same

- Schema reading: tables and views with columns, primary keys, auto increment /
  identity columns, nullability, defaults, comments, indexes and foreign keys.
- Every `BuildSqlOptions` option and `Where` operator from the
  [query builder](query-builder.md): templates, slices (`IN (...)`), `nil` (`IS NULL`),
  `~`, `~*`, `$`, `^`, paging and ordering.
- `Insert` returns the new id for a table with an auto increment primary key.
- `Upsert` finds the conflict target in the primary key or a unique index.
- `SelectAndRunEach`, `SelectAndScanEach`, `SelectOneAndScan`, `SelectToMap(s)`.
- [Code generation](code-generation.md) with `generate_db -driver mysql|sqlite|oracle`.

## How the SQL differs

The builder writes PostgreSQL-style SQL and asks the table's `dbEngine.Dialect`
for the parts that differ. You write the same Go code for every database.

|                | PostgreSQL                           | MySQL / MariaDB                            | SQLite                        | Oracle                                   |
|----------------|--------------------------------------|--------------------------------------------|-------------------------------|------------------------------------------|
| placeholders   | `$1`                                 | `?`                                        | `?`                           | `:1`                                     |
| slice argument | `=ANY($1)`                           | `IN (?, ?)`                                | `IN (?, ?)`                   | `IN (:1, :2)`                            |
| paging         | `offset 20 fetch first 10 rows only` | `LIMIT 10 OFFSET 20`                       | `LIMIT 10 OFFSET 20`          | `OFFSET 20 ROWS FETCH NEXT 10 ROWS ONLY` |
| `~name`        | `name ~ $1`                          | `name COLLATE utf8mb4_bin REGEXP ?`        | `name REGEXP ?`               | `REGEXP_LIKE(name, :1)`                  |
| `~*name`       | `name ~* $1`                         | `name COLLATE utf8mb4_general_ci REGEXP ?` | `name REGEXP ('(?i)' \|\| ?)` | `REGEXP_LIKE(name, :1, 'i')`             |
| Upsert         | `ON CONFLICT (...) DO UPDATE`        | `ON DUPLICATE KEY UPDATE`                  | `ON CONFLICT (...) DO UPDATE` | `MERGE`                                  |
| new id         | `RETURNING id`                       | `LAST_INSERT_ID()`                         | `last_insert_rowid()`         | `RETURNING id INTO :n`                   |

The SQL each dialect produces is pinned by the `ExampleDialect` tests of each package.

Hand-written SQL that you pass to `db.Conn` methods (`SelectToMaps`,
`ExecDDL`, ...) is sent as written, so use the database's own placeholders there.

## Go types of columns

Used by the code generator; nullable columns get the `sql.Null*` type.

| Kind of column | PostgreSQL            | MySQL / MariaDB                                   | SQLite             | Oracle                         | Go                                                          |
|----------------|-----------------------|---------------------------------------------------|--------------------|--------------------------------|-------------------------------------------------------------|
| boolean        | `bool`                | `tinyint(1)`, `bool`                              | `boolean`          | `boolean`                      | `bool` / `sql.NullBool`                                     |
| small integer  | `int2`                | `tinyint`, `smallint`                             |                    | `number(p≤9)`                  | `int8`, `int16`, `int32` / `sql.NullInt16`, `sql.NullInt32` |
| integer        | `int4`, `int8`        | `int`, `bigint` (`unsigned` → `uint32`, `uint64`) | `integer`          | `number(p,0)`, identity        | `int32`, `int64` / `sql.NullInt64`                          |
| decimal, float | `numeric`, `float8`   | `decimal`, `double`, `float`                      | `real`, `decimal`  | `number(p,s)`, `binary_double` | `float64` / `sql.NullFloat64`                               |
| text           | `text`, `varchar`     | `varchar`, `text`, `enum`, `json`                 | `text`, `varchar`  | `varchar2`, `clob`             | `string` / `sql.NullString`                                 |
| binary         | `bytea`               | `blob`, `varbinary`                               | `blob`             | `blob`, `raw`                  | `[]byte`                                                    |
| date, time     | `date`, `timestamptz` | `date`, `datetime`, `timestamp`                   | `date`, `datetime` | `date`, `timestamp`            | `time.Time` / `sql.NullTime`                                |

## Notes per database

**MySQL / MariaDB**

- `parseTime=true` is always added to the connection, so date and time columns scan into `time.Time`.
- `DECIMAL` values come back as `float64` from `SelectAndRunEach` and the `SelectToMap` helpers.
- Regular expression filters use the `utf8mb4_bin` and `utf8mb4_general_ci` collations,
  so they need `utf8mb4` columns (the default of MySQL 8 and MariaDB).
- `Upsert` uses `VALUES(col)`. MySQL 8.0.20+ marks it as deprecated with a warning, but it
  still works there and is the form MariaDB supports.

**SQLite**

- Foreign keys are switched on and `busy_timeout` is set to 5 s for every connection.
- A `REGEXP` function backed by Go's `regexp` package is registered by `sqlite.NewConn()`.
- A single `INTEGER PRIMARY KEY` column is the rowid, so it is reported as auto increment.
- `:memory:` is private to one connection, so the pool is limited to one connection for it.
  `file:name?mode=memory&cache=shared` shares one in-memory database between connections.

**Oracle**

- Tables and views of the connected user's schema are read.
- Unquoted Oracle names are upper case in the data dictionary. dbEngine shows them in lower
  case (`users.email`) and writes them unquoted, so Oracle resolves them as usual.
- `Upsert` with `MERGE` returns the number of merged rows, not an id.
- Raw SQL statements must not end with `;` (PL/SQL blocks keep their `END;`).

## Not supported outside PostgreSQL (yet)

- DDL-file migrations (`CfgDB.PathCfg`): `NewDB` returns `dbEngine.ErrMigrationsNotSupported`.
  Create the schema with your own SQL or migration tool.
- Stored functions and procedures in `db.Routines`, and user-defined types in `db.Types`.
- Range and array conditions (`pgtype.Range` arguments, `@>` on array columns), `COPY`,
  LISTEN/NOTIFY, and the Excel/CSV importers, which use pgx.

## Adding another database

The `mysql`, `sqlite` and `oracle` packages are thin: each one is a
`sqldb.Driver` (connection string, schema queries, type mapping, insert id)
and a `dbEngine.Dialect` (placeholders, quoting, paging, regex, upsert).
`dbEngine/sqldb` does the rest over `database/sql`. To add a database:

1. Copy one of the three packages and adapt the schema queries and the dialect.
2. Run the shared conformance suite against a real server:

   ```go
   func TestMyDB(t *testing.T) {
       sqldbtest.Run(t, sqldbtest.Setup{URL: url, Conn: mydb.NewConn, Create: ddl, Drop: drop})
   }
   ```

3. Add the driver name to `newConn` in `cmd/generate_db`.
