// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package schema

import (
	"strings"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/psql"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqldb"
)

func newColumn(col dbEngine.Column, driver string) Column {
	c := Column{
		Name:          col.Name(),
		DBType:        col.Type(),
		Comment:       oneLine(col.Comment()),
		Nullable:      col.IsNullable() && !col.Primary(),
		Primary:       col.Primary(),
		AutoIncrement: col.AutoIncrement(),
		HasDefault:    col.Default() != nil,
		Length:        col.CharacterMaximumLength(),
	}

	switch tc := col.(type) {
	case *psql.Column:
		postgresType(&c, tc)
	case *sqldb.Column:
		c.Precision, c.Scale = tc.Precision, tc.Scale
		c.DBType = tc.FullType
		switch driver {
		case MySQL:
			mysqlType(&c, tc.ColumnInfo)
		case SQLite:
			sqliteType(&c, tc.ColumnInfo)
		case Oracle:
			oracleType(&c, tc.ColumnInfo)
		}
	}

	return c
}

var postgresTypes = map[string]Type{
	"bool": Bool, "int2": Int16, "int4": Int32, "int8": Int64, "float4": Float32, "float8": Float64,
	"numeric": Decimal, "money": Decimal, "varchar": Text, "bpchar": Text, "text": Text, "citext": Text,
	"name": Text, "bytea": Bytes, "date": Date, "time": Time, "timestamp": Timestamp, "timestamptz": TimestampTZ,
	"json": JSON, "jsonb": JSON, "uuid": UUID,
}

func postgresType(c *Column, col *psql.Column) {
	postgresUDT(c, col.UdtName)
}

// postgresUDT sets the logical type from a PostgreSQL udt name ("int4", "_text").
func postgresUDT(c *Column, udt string) {
	if elem, ok := strings.CutPrefix(udt, "_"); ok {
		c.Array, udt = true, elem
	}

	t, ok := postgresTypes[udt]
	c.Type = t
	if !ok {
		// enums, domains, ranges, inet, interval ...: exchanged as text
		c.Cast = udt
		if c.Array {
			c.Cast += "[]"
		}
	}
}

func mysqlType(c *Column, info sqldb.ColumnInfo) {
	c.Unsigned = strings.Contains(info.FullType, "unsigned")
	switch info.Type {
	case "tinyint":
		if info.FullType == "tinyint(1)" {
			c.Type = Bool
		} else {
			c.Type = Int16
		}
	case "bool", "boolean":
		c.Type = Bool
	case "smallint", "year":
		c.Type = Int16
	case "mediumint", "int", "integer":
		c.Type = Int32
	case "bigint":
		c.Type = Int64
	case "float":
		c.Type = Float32
	case "double", "real":
		c.Type = Float64
	case "decimal", "numeric":
		c.Type = Decimal
	case "binary", "varbinary", "blob", "tinyblob", "mediumblob", "longblob":
		c.Type = Bytes
	case "date":
		c.Type = Date
	case "time":
		c.Type = Time
	case "datetime", "timestamp":
		c.Type = Timestamp
	case "json":
		c.Type = JSON
	default:
		c.Type = Text
	}
}

func sqliteType(c *Column, info sqldb.ColumnInfo) {
	t := info.Type
	switch {
	case t == "boolean" || t == "bool":
		c.Type = Bool
	case t == "date":
		c.Type = Date
	case t == "datetime" || t == "timestamp":
		c.Type = Timestamp
	case strings.Contains(t, "int"):
		c.Type = Int64
	case strings.Contains(t, "char") || strings.Contains(t, "clob") || strings.Contains(t, "text"):
		c.Type = Text
	case strings.Contains(t, "blob") || t == "":
		c.Type = Bytes
	case strings.Contains(t, "real") || strings.Contains(t, "float") || strings.Contains(t, "double"),
		strings.Contains(t, "numeric") || strings.Contains(t, "decimal"):
		c.Type = Float64
	default:
		c.Type = Text
	}
}

func oracleType(c *Column, info sqldb.ColumnInfo) {
	switch t := info.Type; {
	case t == "number" || t == "integer" || t == "int" || t == "smallint":
		switch {
		case info.AutoIncrement || (info.Primary && info.Scale <= 0):
			c.Type = Int64
		case info.Scale == 0 && info.Precision > 0 && info.Precision <= 4:
			c.Type = Int16
		case info.Scale == 0 && info.Precision > 0 && info.Precision <= 9:
			c.Type = Int32
		case info.Scale == 0:
			c.Type = Int64
		case info.Scale > 0:
			c.Type = Decimal
		default:
			c.Type = Float64
		}
	case t == "float" || t == "binary_double":
		c.Type = Float64
	case t == "binary_float":
		c.Type = Float32
	case t == "boolean":
		c.Type = Bool
	case t == "date":
		c.Type = Timestamp // Oracle DATE has a time part
	case strings.HasPrefix(t, "timestamp"):
		if strings.Contains(t, "time zone") {
			c.Type = TimestampTZ
		} else {
			c.Type = Timestamp
		}
	case t == "raw" || t == "long raw" || t == "blob":
		c.Type = Bytes
	case t == "json":
		c.Type = JSON
	default:
		c.Type = Text
	}
}
