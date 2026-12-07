# Contributing

Thank you for helping. Bug reports, documentation fixes and pull requests are all welcome.

## Set up

```sh
git clone https://github.com/ruslanBik4/dbEngine.git
cd dbEngine
docker compose up -d     # PostgreSQL for integration tests and examples
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/dbengine?sslmode=disable"
```

## Before you open a pull request

```sh
make check        # gofmt, go vet, unit tests
make test-db      # also the PostgreSQL integration tests and the examples
make test-other   # MySQL, MariaDB and Oracle (docker compose --profile all up -d)
make lint         # golangci-lint
```

- Add a test for a bug fix. SQL builder behaviour is easiest to pin with an
  `Example` in `dbEngine/example_test.go` (no database needed).
- Database packages (`mysql`, `sqlite`, `oracle`, `sqldb`): run the conformance suite (`dbEngine/sqldb/sqldbtest`) on
  the database you changed; SQLite runs with `go test` alone.
- Migration changes: extend [examples/migrations](examples/migrations) when the
  behaviour is visible there, and update [docs/migrations.md](docs/migrations.md).
- Templates: edit `generators/go/tpl/*.qtpl`, run `go generate ./generators/...`,
  and commit both the `.qtpl` and the generated `.qtpl.go` files.
- Generated example code: if your change alters generator output, regenerate
  `examples/codegen/db` with `make codegen-example`.
- Add a line to the `Unreleased` section of [CHANGELOG.md](CHANGELOG.md).

## Commit messages

Short imperative summary, optionally prefixed with the area:
`migrations: keep default after type change`.

## Reporting bugs

Please include the dbEngine and PostgreSQL versions, the DDL file or options
involved, and the log lines (`[DB_CONFIG]`, `[ERROR_DB_CONFIG]`, `[[PGX_ERROR]]`).
Run with `PGX_LOG=info` to include the SQL that was sent.

Security issues: see [SECURITY.md](SECURITY.md).
