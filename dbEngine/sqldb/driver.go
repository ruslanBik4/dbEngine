// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sqldb

import (
	"context"
	"database/sql"
	"go/types"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

// Driver describes one database for the generic engine: how to connect, which
// SQL dialect it speaks and how to read its schema. Packages mysql, sqlite and
// oracle are Drivers; another database needs only a new Driver.
type Driver interface {
	// Name of the database family, the same as Dialect().Name().
	Name() string
	// DriverName registered in database/sql ("mysql", "sqlite", "oracle").
	DriverName() string
	// DSN turns the CfgDB.Url into the data source name of the driver.
	DSN(url string) (string, error)
	// Dialect for SQL written by dbEngine.SQLBuilder.
	Dialect() dbEngine.Dialect
	// Database returns the name of the current database (or schema).
	Database(ctx context.Context, db Querier) (string, error)
	// Tables lists the tables and views of the current database.
	Tables(ctx context.Context, db Querier) ([]TableInfo, error)
	// Table reads columns and indexes of one table.
	Table(ctx context.Context, db Querier, name string) (*TableInfo, error)
	// Kind maps a column of the database to a Go kind.
	Kind(col ColumnInfo) types.BasicKind
	// InsertID runs an INSERT and returns the generated value of idColumn.
	InsertID(ctx context.Context, db Querier, query string, args []any, idColumn string) (int64, error)
	// Ident converts an identifier read from the database into the form used
	// in dbEngine (e.g. Oracle's upper-case names into lower case).
	Ident(name string) string
}

// Querier is the part of *sql.DB, *sql.Conn and *sql.Tx used by drivers.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// TableInfo is what a Driver reads about a table or view.
type TableInfo struct {
	Name    string
	Type    string // "table" or "view"
	Comment string
	Columns []ColumnInfo
	Indexes dbEngine.Indexes
}

// ColumnInfo is what a Driver reads about a column.
type ColumnInfo struct {
	Name          string
	Type          string // lower-case type name without size: "varchar", "int", "number"
	FullType      string // as declared: "varchar(255)", "number(10,2)"
	Nullable      bool
	Default       any // nil when the column has no default
	MaxLength     int
	Precision     int
	Scale         int
	Primary       bool
	AutoIncrement bool
	Comment       string
	Foreign       *dbEngine.ForeignKey
}
