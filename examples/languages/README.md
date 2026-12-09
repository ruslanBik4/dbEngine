# The same shop in C#, Rust, Kotlin, C++ and Python

`generate.sh` creates `shop.db` from the SQLite schema of
[codegen-sqlite](../codegen-sqlite) and runs `cmd/generate_db` five times:

| Folder    | `-lang`  | Library                        | Build and run                                                           |
|-----------|----------|--------------------------------|-------------------------------------------------------------------------|
| `csharp/` | `csharp` | Dapper + Microsoft.Data.Sqlite | `dotnet run`                                                            |
| `rust/`   | `rust`   | sqlx                           | `cargo run`                                                             |
| `kotlin/` | `kotlin` | Exposed + sqlite-jdbc          | `gradle run --args="$PWD/../shop.db"`                                   |
| `cpp/`    | `cpp`    | SOCI + sqlite3 backend         | `cmake -S . -B build && cmake --build build && ./build/shop ../shop.db` |
| `python/` | `python` | dataclasses + sqlite3          | `python3 main.py`                                                       |

Each program does the same thing: an upsert of a customer on the unique email,
an insert of an order that returns its new id, a find by key, an update, and a
select with a condition. The generated code is in `csharp/Data`, `rust/src/db`,
`kotlin/src/main/kotlin/shop/db`, `cpp/db` and `python/shop_db`; do not edit it, run
`./generate.sh` after changing the schema.

```sh
cd examples/languages
./generate.sh                       # needs Go; creates shop.db and regenerates the code
(cd csharp && dotnet run)
(cd rust && cargo run)
```

Generating from MySQL, MariaDB, PostgreSQL or Oracle works the same way with
`-driver` and `-db_url`; see [docs/other-languages.md](../../docs/other-languages.md).
