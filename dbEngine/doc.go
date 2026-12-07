// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

/*
Package dbEngine is a schema-aware layer over a SQL database (PostgreSQL via
the psql subpackage) that does three jobs:

  - reads the live schema (tables, columns, indexes, types, functions) into
    Go values, so queries are checked against real column names;
  - keeps the database in sync with plain DDL files (declarative migrations):
    missing tables are created, changed columns are altered, views, functions,
    types and roles are replaced;
  - builds and runs SQL with functional options instead of string concatenation.

# Connecting

Settings are passed in the context under DB_SETTING; the Connection does the
real work (see package psql):

	cfg := dbEngine.CfgDB{
		Url:       "postgres://user:pass@localhost:5432/app?sslmode=disable",
		GetSchema: &struct{}{},        // read tables, routines & types
		PathCfg:   new("cfg/DB"),       // optional: apply DDL files first
	}
	ctx := context.WithValue(context.Background(), dbEngine.DB_SETTING, cfg)
	db, err := dbEngine.NewDB(ctx, psql.NewConn(nil, nil, nil))

An empty Url makes pgx read the standard PG* environment variables.

# Querying

Every Table from DB.Tables accepts the same BuildSqlOptions:

	users := db.Tables["users"]
	err := users.SelectAndRunEach(ctx,
		func(values []any, columns []dbEngine.Column) error {
			fmt.Println(values...)
			return nil
		},
		dbEngine.ColumnsForSelect("id", "name"),
		dbEngine.WhereForSelect(">=age"),
		dbEngine.ArgsForSelect(18),
		dbEngine.OrderBy("name"),
	)

	id, err := users.Insert(ctx,
		dbEngine.Columns("name", "email"),
		dbEngine.Values("Ann", "ann@example.com"))

Unknown column names are rejected with ErrNotFoundColumn before any SQL is
sent. A column name in Where may start with an operator that replaces the
default equality:

	>  <  >=  <=  <>     plain comparison:      age >= $1
	~                    regexp match:          name ~ $1
	~*                   case-insensitive:      name ~* $1
	$                    ends with:             email ~ concat('.*', $1, '$')
	^                    contains:              name ~ concat('^.*', $1)

Argument types change the condition too: a slice gives "= ANY($n)" (or "@>"
for array columns), nil gives "IS NULL", and pgtype.Range values give range
containment.

# Migrations

When CfgDB.PathCfg is set, NewDB walks these folders in order and applies
every *.ddl file it finds:

	roles/  types/  table/  view/  func/

A table file is named after its table (table/users.ddl) and starts with
CREATE TABLE. A new table is created as written. For an existing table the
CREATE TABLE is compared with the live columns: new columns are added, and
type, length, default and NOT NULL changes are altered. Columns missing from
the file are never dropped automatically. A column changing from an array to a scalar type is accepted only
for json/jsonb (the array is kept as a JSON array); other array to scalar
changes would lose data, so they are refused with ErrArrayToScalar and must be
done by hand. Indexes, constraints and comments in the same file are compared
with the live ones and changed when they differ; INSERT seed rows get ON
CONFLICT DO NOTHING appended. Other statements (ALTER TABLE, UPDATE, GRANT)
are executed on every start, so write them to be idempotent.

See the docs folder of the repository for the full guide.
*/
package dbEngine
