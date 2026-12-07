// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package schema turns a database read by dbEngine into a language-neutral
// description (tables, columns with logical types, keys) and writes the SQL
// statements that the generators for other languages (C#, Rust, Kotlin, C++)
// put into their code.
package schema

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/psql"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqldb"
)

// Database families.
const (
	Postgres = "postgres"
	MySQL    = "mysql"
	SQLite   = "sqlite"
	Oracle   = "oracle"
)

// Type is the logical type of a column, independent of database and language.
type Type int

// Logical types.
const (
	Text Type = iota // any text; also the fallback for types a language has no mapping for
	Bool
	Int16
	Int32
	Int64
	Float32
	Float64
	Decimal
	Bytes
	Date
	Time
	Timestamp   // without time zone
	TimestampTZ // with time zone
	JSON
	UUID
)

var typeNames = [...]string{"Text", "Bool", "Int16", "Int32", "Int64", "Float32", "Float64", "Decimal", "Bytes",
	"Date", "Time", "Timestamp", "TimestampTZ", "JSON", "UUID"}

func (t Type) String() string { return typeNames[t] }

// Column of a table.
type Column struct {
	Name          string
	DBType        string // type name in the database
	Comment       string
	Type          Type
	Unsigned      bool // MySQL unsigned integers
	Array         bool // PostgreSQL array of Type
	Nullable      bool
	Primary       bool
	AutoIncrement bool
	HasDefault    bool
	Length        int // characters of varchar/char, 0 = unlimited
	Precision     int
	Scale         int
	// Cast is the database type the value must be cast to on write and read as
	// text, for PostgreSQL types without a mapping (enums, ranges, inet, ...).
	Cast string
}

// Table or view.
type Table struct {
	Name    string
	View    bool
	Comment string
	Columns []Column
	// Primary key columns, in table order.
	Primary []Column
	// AutoIncrement is the generated key column (nil if there is none).
	AutoIncrement *Column
	// Conflict is the column set an upsert matches rows on: the primary key, or
	// for an auto increment key the first unique index of other columns. Empty
	// when the table cannot be upserted.
	Conflict []Column
}

// Schema of a database.
type Schema struct {
	Driver   string
	Database string
	Tables   []Table
}

// FromDB describes the tables of db (sorted by name). driver is one of the
// family constants.
func FromDB(ctx context.Context, db *dbEngine.DB, driver string) (*Schema, error) {
	switch driver {
	case Postgres, MySQL, SQLite, Oracle:
	default:
		return nil, fmt.Errorf("unknown database %q", driver)
	}

	s := &Schema{Driver: driver, Database: db.Name}

	var keys map[string]pgKey
	if driver == Postgres {
		var err error
		if keys, err = postgresKeys(ctx, db.Conn); err != nil {
			return nil, err
		}
	}

	names := make([]string, 0, len(db.Tables))
	for name := range db.Tables {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		s.Tables = append(s.Tables, newTable(db.Tables[name], driver, keys))
	}

	return s, nil
}

func newTable(t dbEngine.Table, driver string, keys map[string]pgKey) Table {
	table := Table{Name: t.Name(), Comment: oneLine(t.Comment())}
	switch tt := t.(type) {
	case *sqldb.Table:
		table.View = tt.Type() == "view"
	case *psql.Table:
		table.View = tt.Type != "BASE TABLE" && tt.Type != "" && tt.Type != "table"
	}

	for _, col := range t.Columns() {
		c := newColumn(col, driver)
		if keys != nil { // psql marks unique columns as Primary and DEFAULT now() as AutoIncrement
			k := keys[t.Name()+"."+col.Name()]
			c.Primary, c.AutoIncrement = k.primary, k.generated
			c.Nullable = col.IsNullable() && !k.primary
		}
		table.Columns = append(table.Columns, c)
		if c.Primary {
			table.Primary = append(table.Primary, c)
		}
	}
	for i := range table.Columns {
		if table.Columns[i].AutoIncrement && table.Columns[i].Primary {
			table.AutoIncrement = &table.Columns[i]
		}
	}

	if table.View {
		table.Primary, table.AutoIncrement = nil, nil
		return table
	}

	table.Conflict = conflictTarget(table, t.Indexes())

	return table
}

func conflictTarget(table Table, indexes dbEngine.Indexes) []Column {
	if len(table.Primary) > 0 && table.AutoIncrement == nil {
		return table.Primary
	}

	for _, ind := range indexes {
		if !ind.Unique || strings.TrimSpace(ind.Expr) != "" || len(ind.Columns) == 0 {
			continue
		}

		cols := make([]Column, 0, len(ind.Columns))
		for _, name := range ind.Columns {
			if c, ok := table.Column(name); ok && !c.AutoIncrement {
				cols = append(cols, c)
			}
		}
		if len(cols) == len(ind.Columns) {
			return cols
		}
	}

	return nil
}

// Column returns the column name.
func (t Table) Column(name string) (Column, bool) {
	for _, c := range t.Columns {
		if c.Name == name {
			return c, true
		}
	}

	return Column{}, false
}

// Writable returns the columns an INSERT writes: all except the auto increment one.
func (t Table) Writable() []Column {
	res := make([]Column, 0, len(t.Columns))
	for _, c := range t.Columns {
		if !c.AutoIncrement {
			res = append(res, c)
		}
	}

	return res
}

// NonKey returns the columns that are not part of the primary key.
func (t Table) NonKey() []Column {
	res := make([]Column, 0, len(t.Columns))
	for _, c := range t.Columns {
		if !c.Primary {
			res = append(res, c)
		}
	}

	return res
}

// CanUpdate reports whether an update by primary key is possible.
func (t Table) CanUpdate() bool { return !t.View && len(t.Primary) > 0 && len(t.NonKey()) > 0 }

// CanUpsert reports whether an upsert is possible.
func (t Table) CanUpsert() bool { return !t.View && len(t.Conflict) > 0 }

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
