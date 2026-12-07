// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sqldb

import (
	"database/sql"
	"go/types"
	"strings"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

// Column implements dbEngine.Column for tables and query results.
type Column struct {
	ColumnInfo
	kind  types.BasicKind
	table *Table
}

func newColumn(info ColumnInfo, kind types.BasicKind, table *Table) *Column {
	return &Column{ColumnInfo: info, kind: kind, table: table}
}

// newResultColumn describes a column of a query result.
func newResultColumn(driver Driver, ct *sql.ColumnType) *Column {
	info := ColumnInfo{
		Name: driver.Ident(ct.Name()),
		Type: strings.ToLower(ct.DatabaseTypeName()),
	}
	info.FullType = info.Type
	if nullable, ok := ct.Nullable(); ok {
		info.Nullable = nullable
	} else {
		info.Nullable = true
	}
	if length, ok := ct.Length(); ok {
		info.MaxLength = int(length)
	}
	if precision, scale, ok := ct.DecimalSize(); ok {
		info.Precision, info.Scale = int(precision), int(scale)
	}

	return newColumn(info, driver.Kind(info), nil)
}

// BasicType returns the Go kind of the column.
func (c *Column) BasicType() types.BasicKind { return c.kind }

// BasicTypeInfo returns types.BasicInfo of the column.
func (c *Column) BasicTypeInfo() types.BasicInfo {
	return basicInfo(c.kind)
}

// CheckAttr is used by DDL migrations, which are PostgreSQL only.
func (c *Column) CheckAttr(string) []dbEngine.FlagColumn { return nil }

// CharacterMaximumLength of text columns.
func (c *Column) CharacterMaximumLength() int { return c.MaxLength }

// Comment of column.
func (c *Column) Comment() string { return c.ColumnInfo.Comment }

// Name of column.
func (c *Column) Name() string { return c.ColumnInfo.Name }

// AutoIncrement reports an auto increment / identity column.
func (c *Column) AutoIncrement() bool { return c.ColumnInfo.AutoIncrement }

// IsNullable reports whether the column accepts NULL.
func (c *Column) IsNullable() bool { return c.Nullable }

// Default value of the column as read from the schema.
func (c *Column) Default() any { return c.ColumnInfo.Default }

// SetDefault sets the default value.
func (c *Column) SetDefault(v any) { c.ColumnInfo.Default = v }

// Foreign key of the column or nil.
func (c *Column) Foreign() *dbEngine.ForeignKey { return c.ColumnInfo.Foreign }

// UserDefinedType is not used outside PostgreSQL.
func (c *Column) UserDefinedType() *dbEngine.Types { return nil }

// Table of the column (nil for query results).
func (c *Column) Table() dbEngine.Table {
	if c.table == nil {
		return nil
	}

	return c.table
}

// Primary reports a primary key column.
func (c *Column) Primary() bool { return c.ColumnInfo.Primary }

// Type of the column in the database (lower case, without size).
func (c *Column) Type() string { return c.ColumnInfo.Type }

// Required reports that a value must be given on insert.
func (c *Column) Required() bool {
	return !c.Nullable && c.ColumnInfo.Default == nil && !c.ColumnInfo.AutoIncrement
}

// SetNullable sets the nullable flag.
func (c *Column) SetNullable(f bool) { c.Nullable = f }

// IsArray is always false: these databases have no array columns.
func (c *Column) IsArray() bool { return false }
