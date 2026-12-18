// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

/*
Package psql implements the dbEngine interfaces (Connection, Table, Routine,
Column) for PostgreSQL on top of a pgx v5 connection pool.

Most programs only create a Conn and pass it to dbEngine.NewDB, which calls
InitConn and reads the schema:

	conn := psql.NewConnWithOptions(
		psql.NoticeHandler(psql.PrintNotice), // log RAISE NOTICE/WARNING
	)
	db, err := dbEngine.NewDB(ctx, conn)

Conn can also be used on its own for raw SQL, still with schema-aware results:

	conn := psql.NewConn(nil, nil, nil)
	if err := conn.InitConn(ctx, os.Getenv("DATABASE_URL")); err != nil { ... }
	rows, err := conn.SelectToMaps(ctx, "select id, name from users where age > $1", 18)

# Options

NewConnWithOptions accepts AfterConnect and BeforeAcquire (pool hooks),
NoticeHandler (server notices), and Channels with ChannelHandler, which start a
goroutine per channel that runs LISTEN on its own connection (outside the
pool) and passes every NOTIFY to the handler. A broken connection is reopened;
after that the handler gets a marker (IsReconnectMarker), since notifications
sent meanwhile are lost.

# Environment

	PGX_MAX_CONNS  maximum pool size (pgx default otherwise)
	PGX_LOG        pgx trace level: trace, debug, info, warn, error (default), none

The connection URL itself follows pgx: a postgres:// URL or key=value DSN, and
an empty URL uses the standard PGHOST, PGPORT, PGUSER, PGPASSWORD and
PGDATABASE variables.
*/
package psql
