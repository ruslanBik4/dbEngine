# Code generation

`cmd/generate_db` reads the schema and writes a typed package, here `./db`:

- `database.go`: `Database` (embeds `*dbEngine.DB`), `NewDatabase`, a
  `New<Table>` constructor per table, and `<Function>`, `<Function>Each`,
  `<Function>All` methods for every PL/pgSQL function.
- `<table>.go`: `<Table>` (embeds `*psql.Table`) with `Record`,
  `SelectAll`, `SelectSelfScanEach`, `Insert`, `Update`, `Upsert`, bulk copy
  helpers, and the `<Table>Fields` struct with one typed field per column.

```sh
cd examples/codegen
go run ../../cmd/generate_db -src_path cfg -dst_path ./db   # applies cfg/DB, then generates ./db
go run .
```

`cfg/creator.yaml` holds the generator settings: `dst` (output folder; its
`*.go` files are replaced on every run) and `excluded` (regular expressions of
tables and functions to skip). The `db` folder in this repository was
generated from `cfg/DB`; regenerate it after you change the DDL files.
