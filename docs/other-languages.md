# Code for C#, Rust, Kotlin, C++ and Python

`cmd/generate_db` reads a database with dbEngine and can write the data access
layer in other languages too. Each language uses its own common database
library, so the generated code needs neither Go nor dbEngine at run time:

| `-lang`        | Library                                                       | Databases                                                     |
|----------------|---------------------------------------------------------------|---------------------------------------------------------------|
| `go` (default) | dbEngine                                                      | PostgreSQL, MySQL/MariaDB, SQLite, Oracle                     |
| `csharp`       | [Dapper](https://github.com/DapperLib/Dapper) over ADO.NET    | PostgreSQL, MySQL/MariaDB, SQLite, Oracle                     |
| `rust`         | [sqlx](https://github.com/launchbadge/sqlx) 0.8 (async)       | PostgreSQL, MySQL/MariaDB, SQLite (sqlx has no Oracle driver) |
| `kotlin`       | [JetBrains Exposed](https://github.com/JetBrains/Exposed) 1.x | PostgreSQL, MySQL/MariaDB, SQLite, Oracle                     |
| `cpp`          | [SOCI](https://github.com/SOCI/soci) 4.0+, C++17              | PostgreSQL, MySQL/MariaDB, SQLite, Oracle                     |
| `python`       | dataclasses + DB-API 2.0 (PEP 249), Python 3.10+              | PostgreSQL, MySQL/MariaDB, SQLite, Oracle                     |
| `proto`        | Protocol Buffers + Go server (grpc-go or connect-go), see [Protobuf API](protobuf.md) | PostgreSQL, MySQL/MariaDB, SQLite, Oracle |

```sh
go run github.com/ruslanBik4/dbEngine/cmd/generate_db -driver mysql -db_url "mysql://root:root@localhost:3306/shop" \
    -lang csharp -package Shop.Data -dst_path ./Data
```

| Flag                                           |                                                                                                                                       |
|------------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------|
| `-lang`                                        | `go`, `csharp`, `rust`, `kotlin`, `cpp`, `python` or `proto` (with `-transport` and `-module`, see [Protobuf API](protobuf.md))        |
| `-package`                                     | C# namespace, Kotlin package or C++ namespace; default: the last folder of `-dst_path`. Python: the package is the `-dst_path` folder |
| `-driver`, `-db_url`, `-src_path`, `-dst_path` | as for Go code, see [Code generation](code-generation.md)                                                                             |

`creator.yaml` `excluded` patterns apply to every language. Every combination in
the table was compiled and run against a real server: insert returning the new
id, find, update, upsert on a unique column, upsert on a composite key, a table
without a key, a view and delete. The one exception is C++ on Oracle, which was
only compiled, because the test machine had no SOCI Oracle backend.
[examples/languages](../examples/languages) has a small program per language,
and CI builds and runs them.

### Without a database

The generators work on a `schema.Schema`. `schema.FromDB` reads it from a connection;
`schema.FromDDL(script, schema.Postgres, "shop")` reads it from `CREATE TABLE` statements (plus unique indexes, added
keys, identity columns and comments, as `pg_dump -s`, `mysqldump
--no-data` and `mariadb-dump --no-data` write them) and gives the same result:

```go
s, err := schema.FromDDL(ddl, schema.MySQL, "shop")
if err != nil {
	return err
}
err = csharp.Generate(s, csharp.Options{Dst: "Data", Namespace: "Shop.Data"})
```

[`generators/codegenapi`](../generators/codegenapi) and [`x402pay`](../x402pay) offer this as a paid HTTP API, see
[Paid codegen API](x402-service.md).

## What is generated

For every table and view, in every language:

|               | C#                          | Rust                        | Kotlin                                   | C++                        | Python                       |
|---------------|-----------------------------|-----------------------------|------------------------------------------|----------------------------|------------------------------|
| row type      | `class Users`               | `struct Users` (`FromRow`)  | `data class Users` + `object UsersTable` | `struct Users`             | `@dataclass class Users`     |
| all rows      | `SelectAllAsync()`          | `select_all(db)`            | `selectAll()`                            | `select_all(db)`           | `repo.select_all()`          |
| filtered      | `SelectAsync(where, param)` | `SELECT_SQL` + your `WHERE` | `select(UsersTable.email eq x)`          | `select(db, where, bind)`  | `repo.select(where, params)` |
| by key        | `FindAsync(id)`             | `find(db, id)`              | `find(id)`                               | `find(db, id)`             | `repo.find(id)`              |
| insert        | `InsertAsync(row)` → new id | `insert(db, &row)` → new id | `insert(row)` → new id                   | `insert(db, row)` → new id | `repo.insert(row)` → new id  |
| update by key | `UpdateAsync(row)`          | `update(db, &row)`          | `update(row)`                            | `update(db, row)`          | `repo.update(row)`           |
| upsert        | `UpsertAsync(row)`          | `upsert(db, &row)`          | `upsert(row)`                            | `upsert(db, row)`          | `repo.upsert(row)`           |
| delete by key | `DeleteAsync(id)`           | `delete(db, id)`            | `delete(id)`                             | `remove(db, id)`           | `repo.delete(id)`            |

- Views get only the select functions; tables without a primary key get no find, update or delete.
- Insert skips the auto increment column and returns its new value. Tables without one return the number of rows.
- Upsert matches rows on the primary key. When the key is auto increment, it uses the first unique index instead
  (`email` above). A table with neither gets no upsert.
- The SQL of every statement is a public constant (`SelectSql`, `SELECT_SQL`, `select_sql`, ...), so you can
  extend it with your own conditions.
- C# repositories take an `IDbConnection`. Rust functions take any `sqlx::Executor` (a pool, a connection or
  a transaction). Kotlin functions run inside an Exposed `transaction { }`. C++ functions take a `soci::session`.
  Python repositories take a DB-API connection (`UsersRepository(conn)`) and do not commit.

## Types

| Column                    | C#                        | Rust                                    | Kotlin                    | C++                             | Python                                 |
|---------------------------|---------------------------|-----------------------------------------|---------------------------|---------------------------------|----------------------------------------|
| boolean                   | `bool`                    | `bool`                                  | `Boolean`                 | `bool`                          | `bool`                                 |
| smallint / int / bigint   | `short` / `int` / `long`  | `i16` / `i32` / `i64`                   | `Short` / `Int` / `Long`  | `int` / `int` / `std::int64_t`  | `int`                                  |
| MySQL unsigned            | `ushort`, `uint`, `ulong` | `u16`, `u32`, `u64`                     | `UShort`, `UInt`, `ULong` | `std::int64_t`, `std::uint64_t` | `int`                                  |
| float, double             | `float`, `double`         | `f32`, `f64`                            | `Float`, `Double`         | `double`                        | `float`                                |
| decimal                   | `decimal`                 | `rust_decimal::Decimal`                 | `BigDecimal`              | `double`                        | `decimal.Decimal`                      |
| text, varchar, json, enum | `string`                  | `String` (`serde_json::Value` for json) | `String`                  | `std::string`                   | `str` (json: `Any`, the decoded value) |
| binary, blob              | `byte[]`                  | `Vec<u8>`                               | `ByteArray`               | `std::vector<unsigned char>`    | `bytes`                                |
| date                      | `DateTime`                | `chrono::NaiveDate`                     | `LocalDate`               | `std::tm`                       | `datetime.date`                        |
| timestamp                 | `DateTime`                | `chrono::NaiveDateTime`                 | `LocalDateTime`           | `std::tm`                       | `datetime.datetime`                    |
| timestamptz               | `DateTime` (UTC)          | `chrono::DateTime<Utc>`                 | `OffsetDateTime`          | `std::tm`                       | `datetime.datetime` (aware)            |
| uuid (PostgreSQL)         | `Guid`                    | `uuid::Uuid`                            | `java.util.UUID`          | `std::string`                   | `uuid.UUID`                            |
| PostgreSQL array          | `T[]`                     | `Vec<T>`                                | `List<T>`                 | `std::string` (`{1,2}`)         | `list[T]`                              |
| nullable                  | `T?`                      | `Option<T>`                             | `T?`                      | `std::optional<T>`              | `T \| None` = None                     |

PostgreSQL enums, domains and other types without a mapping are read as text and
cast back on write (`CAST(:p AS my_enum)`), so they are plain strings in every language.

## Dependencies

**C#** (.NET 8+):

```xml
<PackageReference Include="Dapper" Version="2.1.*" />
<!-- one of: Npgsql, MySqlConnector, Microsoft.Data.Sqlite, Oracle.ManagedDataAccess.Core -->
```

**Rust**:

```toml
sqlx = { version = "0.8", features = ["runtime-tokio", "macros", "postgres", "chrono", "json", "rust_decimal", "uuid"] }
```

Use the `mysql` or `sqlite` feature for those databases, and only the type features your columns need.

**Kotlin** (Gradle):

```kotlin
implementation("org.jetbrains.exposed:exposed-core:1.6.1")
implementation("org.jetbrains.exposed:exposed-jdbc:1.6.1")
implementation("org.jetbrains.exposed:exposed-java-time:1.6.1")
runtimeOnly("org.postgresql:postgresql:42.7.15") // or the JDBC driver of your database
```

**Python** (3.10+): only the DB-API driver of the database, `pip install` one of `psycopg` (3.x),
`PyMySQL` (or `mysqlclient`), `oracledb`; SQLite uses the standard `sqlite3` module.

**C++**: SOCI core and the backend library (`soci_postgresql`, `soci_mysql`, `soci_sqlite3`, `soci_oracle`).
Debian/Ubuntu: `apt install libsoci-dev libboost-dev`.

## Notes per language

**C#**

- Columns map to properties through `[Column("name")]` attributes, so `team_id` becomes `TeamId`
  without changing Dapper's global settings.
- Npgsql wants `DateTime` values of `timestamptz` columns in UTC (`DateTimeKind.Utc`).

**Rust**

- MySQL/MariaDB text columns are read as `CAST(col AS CHAR)`. sqlx decodes text with a binary collation (MariaDB `JSON`,
  `*_bin`) as `BLOB` otherwise.
- SQLite float columns are read as `CAST(col AS REAL)`, because SQLite stores `145.0` in a `DECIMAL`
  column as an integer.

**Kotlin**

- PostgreSQL enum and json columns are `text` columns in Exposed. Add `stringtype=unspecified` to the
  JDBC URL, so PostgreSQL accepts the text parameters.
- MySQL/MariaDB upserts name no conflict keys, because MySQL finds the unique key itself.
- Oracle identity keys are inserted through JDBC with the generated key requested by name. Exposed would
  otherwise expect a sequence.

**C++**

- `dbengine_soci.hpp` converts values by the type SOCI reports, because SOCI 4.0 throws when
  `row.get<int>` meets a `long long` column. It also binds parameters by position.
- Binary columns are exchanged as hex (`encode`/`decode`, `hex`/`unhex`, `RAWTOHEX`/`HEXTORAW`), so every
  backend treats them the same way.
- On Oracle `insert` returns the number of rows, not the new id: SOCI has no portable `RETURNING INTO`.
- `delete` is a C++ keyword, so the function is `remove`.

**Python**

- The generated folder is a package: `__init__.py` re-exports every row class and repository,
  `_dbengine.py` converts values, and every table has its module (`users.py`).
- The SQL uses the parameter style of the driver: `%(name)s` for psycopg and PyMySQL, `:name` for sqlite3
  and oracledb. `select(where, params)` takes conditions in the same style; with `%(name)s`, write a literal
  `%` as `%%`.
- Row classes are `@dataclass(kw_only=True)`: nullable and auto increment fields default to `None`, the
  others must be given. JSON fields hold Python values and are sent with `json.dumps`.
- Fetched values are converted to the field types, so the code reads the same on every driver: SQLite
  dates and booleans, MySQL `TIME` (`timedelta`), Oracle LOBs.
- The code passes `mypy --strict` and `ruff`.
