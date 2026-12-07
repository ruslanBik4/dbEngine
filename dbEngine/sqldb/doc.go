// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

/*
Package sqldb implements the dbEngine interfaces (Connection, Table, Column)
on top of database/sql for any database described by a Driver.

The packages mysql, sqlite and oracle are such Drivers: each one tells sqldb
how to connect, how to read tables, columns, indexes and foreign keys, how to
map column types to Go, and which dbEngine.Dialect its SQL needs. Everything
else (the SQL builder, scanning rows, Insert/Update/Upsert/Delete, raw SQL
helpers) is shared, so a database works exactly like the others:

	db, err := dbEngine.NewDB(ctx, mysql.NewConn())   // or sqlite.NewConn(), oracle.NewConn()
	users := db.Tables["users"]
	id, err := users.Insert(ctx, dbEngine.Columns("name"), dbEngine.Values("Ann"))

# Adding a database

Write a type that implements Driver and a dbEngine.Dialect, return
sqldb.NewConn(yourDriver{}) from a NewConn function, and run the conformance
suite of package sqldbtest against a real server:

	func TestMyDB(t *testing.T) {
		sqldbtest.Run(t, sqldbtest.Setup{URL: url, Conn: mydb.NewConn, Create: ddl, Drop: drop})
	}

# Differences from package psql

DDL-file migrations (CfgDB.PathCfg) are PostgreSQL only: NewDB returns
dbEngine.ErrMigrationsNotSupported. Stored routines and user-defined types are
not read. Raw SQL passed to Conn methods uses the database's own placeholders
(? for MySQL and SQLite, :1 for Oracle); SQL from the builder is converted
automatically.
*/
package sqldb
