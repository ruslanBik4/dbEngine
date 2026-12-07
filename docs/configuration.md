# Configuration

## CfgDB

`dbEngine.NewDB` reads its settings from the context value `dbEngine.DB_SETTING`:

```go
ctx = context.WithValue(ctx, dbEngine.DB_SETTING, dbEngine.CfgDB{...})
db, err := dbEngine.NewDB(ctx, psql.NewConn(nil, nil, nil))
```

Without that value `NewDB` only wraps the connection: nothing is connected or read.

| Field                          | Type        | Meaning                                                                                                                                  |
|--------------------------------|-------------|------------------------------------------------------------------------------------------------------------------------------------------|
| `Url`                          | `string`    | connection string. PostgreSQL: passed to pgx, empty uses the `PG*` environment variables. Other databases: see [Databases](databases.md) |
| `GetSchema`                    | `*struct{}` | non-nil: read tables, routines and types into `db.Tables`, `db.Routines`, `db.Types`                                                     |
| `PathCfg`                      | `*string`   | folder of DDL files to apply on start (see [Migrations](migrations.md)); PostgreSQL only                                                 |
| `Excluded`                     | `[]string`  | regular expressions; matching tables (and routines) are not read                                                                         |
| `CfgCreator.RecreateMaterView` | `*struct{}` | non-nil: drop materialized views before running their `CREATE`                                                                           |
| `TestInit`                     | `*string`   | SQL file executed after migrations, for test data. `""` means `cfg/DB/test_init.ddl`                                                     |
| `Included`                     | `[]string`  | reserved, not used yet                                                                                                                   |

Pointer fields are switches: `GetSchema: &struct{}{}` turns schema reading on,
and `PathCfg: new("cfg/DB")` sets a path. Since Go 1.26, `new` accepts a value.

## psql connection

```go
conn := psql.NewConnWithOptions(
	psql.AfterConnect(func(ctx context.Context, c *pgx.Conn) error {
		// register custom types, set search_path, ...
		return nil
	}),
	psql.BeforeAcquire(func(ctx context.Context, c *pgx.Conn) bool { return true }),
	psql.NoticeHandler(psql.PrintNotice), // log RAISE NOTICE / WARNING with function and line
	psql.Channels("orders", "users"),      // LISTEN on these channels
	psql.ChannelHandler(func(c *pgconn.PgConn, n *pgconn.Notification) {
		log.Printf("%s: %s", n.Channel, n.Payload)
	}),
)
```

`psql.NewConn(afterConnect, beforeAcquire, noticeHandler, channels...)` is the
older positional form of the same settings.

`*psql.Conn` embeds `*pgxpool.Pool`, so the whole pgx pool API (`Acquire`,
`Begin`, `CopyFrom`, `Stat`, ...) is available as well. `conn.GetStat()` returns
the pool statistics as text.

## Environment variables

| Variable                                                                   | Effect                                                                           |
|----------------------------------------------------------------------------|----------------------------------------------------------------------------------|
| `PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD`, `PGDATABASE`, `PGSSLMODE`, ... | used by pgx when `Url` leaves them out                                           |
| `PGX_MAX_CONNS`                                                            | maximum pool size                                                                |
| `PGX_LOG`                                                                  | pgx query log level: `trace`, `debug`, `info`, `warn`, `error` (default), `none` |
| `DATABASE_URL`                                                             | default of `-db_url` in `cmd/generate_db`, and used by the examples              |

## Connection string

Any form pgx accepts:

```
postgres://user:password@host:5432/dbname?sslmode=disable&pool_max_conns=20
host=localhost user=app dbname=app sslmode=disable
```

Pool settings such as `pool_max_conns`, `pool_min_conns` and
`pool_max_conn_lifetime` can be given in the URL.
