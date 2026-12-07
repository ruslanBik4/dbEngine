# One program, several databases

`main.go` creates a `products` table with the database's own DDL, then runs
the same dbEngine code on it: `Insert` (returns the new id), `Upsert` on a
unique column, and a `Select` with a regular expression, ordering and a limit.

```sh
docker compose --profile all up -d   # from the repository root: MySQL, MariaDB, Oracle

go run ./examples/multidb -driver sqlite -url file:multidb.db
go run ./examples/multidb -driver mysql  -url mysql://root:root@localhost:3306/dbengine
go run ./examples/multidb -driver mysql  -url mysql://root:root@localhost:3307/dbengine   # MariaDB
go run ./examples/multidb -driver oracle -url oracle://dbengine:dbengine@localhost:1521/FREEPDB1
```

Output on every database:

```
titles with an 'o' under 100, by price:
  KB-01  Keyboard         49.9
  MS-02  Wireless mouse   24.9
```
