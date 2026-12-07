// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package kotlin generates Kotlin data access code for JetBrains Exposed (1.x)
// from a database schema: one file per table with an Exposed Table object, a
// data class and a repository object.
//
// The code needs exposed-core, exposed-jdbc and exposed-java-time, and the JDBC
// driver of the database. For PostgreSQL enum and json columns, add
// stringtype=unspecified to the JDBC URL, so text parameters are accepted.
package kotlin

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// Options of the generator.
type Options struct {
	Dst     string // output directory
	Package string // Kotlin package of the generated code
}

// Generate writes <Table>.kt for every table of s.
func Generate(s *schema.Schema, opt Options) error {
	parts := strings.Split(opt.Package, ".")
	for i, p := range parts {
		parts[i] = schema.Safe(strings.ToLower(schema.Camel(p)), keywords, "_")
	}
	opt.Package = strings.Join(parts, ".")
	if opt.Package == "" {
		opt.Package = "db"
	}
	if err := os.MkdirAll(opt.Dst, 0o755); err != nil {
		return err
	}

	for _, t := range s.Tables {
		var buf bytes.Buffer
		data := newTable(s, t, opt.Package)
		if err := tpl.Execute(&buf, data); err != nil {
			return fmt.Errorf("%s: %w", t.Name, err)
		}
		if err := os.WriteFile(filepath.Join(opt.Dst, data.Class+".kt"), buf.Bytes(), 0o644); err != nil {
			return err
		}
	}

	return nil
}

var keywords = map[string]bool{}

func init() {
	for _, k := range strings.Fields(`as break class continue do else false for fun if in interface is null object
		package return super this throw true try typealias typeof val var when while`) {
		keywords[k] = true
	}
}

type column struct {
	schema.Column
	DBName                            string // name as stored in the database
	Prop, Type, ColType, Def, Default string
	Blob                              bool
}

type table struct {
	schema.Table
	Package, Driver, Class string
	DBName                 string
	Columns                []column
	Primary                []column
	NonKey                 []column
	Writable               []column
	Conflict               []column
	AutoIncrement          *column
	// OracleInsert is the INSERT with ? placeholders run through JDBC to get the identity value.
	OracleInsert string
	OracleKey    string
}

func newTable(s *schema.Schema, t schema.Table, pkg string) table {
	res := table{Table: t, Package: pkg, Driver: s.Driver, Class: schema.Pascal(t.Name), DBName: dbName(s.Driver, t.Name)}
	byName := map[string]column{}
	for _, c := range t.Columns {
		col := column{Column: c, Prop: schema.Camel(c.Name), DBName: dbName(s.Driver, c.Name)}
		if keywords[col.Prop] || col.Prop == "primaryKey" || col.Prop == "tableName" || col.Prop == "columns" {
			col.Prop = "`" + col.Prop + "`"
		}
		named := c
		named.Name = col.DBName
		col.Def, col.Type, col.Default, col.Blob = exposed(s.Driver, named)
		col.ColType = col.Type
		if col.Blob {
			col.ColType = "ExposedBlob"
		}
		if c.AutoIncrement && c.Primary {
			if s.Driver == schema.Oracle {
				col.Def += ".databaseGenerated()" // identity column, not a sequence
			} else {
				col.Def += ".autoIncrement()"
			}
		}
		if c.Nullable {
			col.Def += ".nullable()"
			col.Type += "?"
			col.ColType += "?"
			col.Default = "null"
		}
		res.Columns = append(res.Columns, col)
		byName[c.Name] = col
	}
	pick := func(cols []schema.Column) []column {
		out := make([]column, len(cols))
		for i, c := range cols {
			out[i] = byName[c.Name]
		}
		return out
	}
	res.Primary, res.NonKey, res.Writable, res.Conflict = pick(t.Primary), pick(t.NonKey()), pick(t.Writable()),
		pick(t.Conflict)
	if t.AutoIncrement != nil {
		c := byName[t.AutoIncrement.Name]
		res.AutoIncrement = &c
		if s.Driver == schema.Oracle {
			st := s.SQL(t, func(schema.Column, int) string { return "?" })
			res.OracleInsert = st.Insert.SQL
			res.OracleKey = strings.ToUpper(t.AutoIncrement.Name)
		}
	}

	return res
}

// dbName returns the identifier Exposed must use: Oracle keeps unquoted names in
// upper case, and Exposed quotes names that are SQL keywords.
func dbName(driver, name string) string {
	if driver == schema.Oracle && name == strings.ToLower(name) {
		return strings.ToUpper(name)
	}

	return name
}

// exposed returns the column definition, the Kotlin type, its default value and whether it is an ExposedBlob.
func exposed(driver string, c schema.Column) (def, typ, zero string, blob bool) {
	n := strconv.Quote(c.Name)
	unsigned := func(signed, unsignedFn, kt, ukt, z, uz string) (string, string, string) {
		if c.Unsigned {
			return unsignedFn + "(" + n + ")", ukt, uz
		}
		return signed + "(" + n + ")", kt, z
	}

	switch {
	case c.Cast != "":
		return "text(" + n + ")", "String", `""`, false
	case c.Array:
		elem, kt, _, _ := exposed(driver, schema.Column{Name: c.Name, Type: c.Type, Length: c.Length})
		_ = elem
		return "array<" + kt + ">(" + n + ")", "List<" + kt + ">", "emptyList()", false
	}

	switch c.Type {
	case schema.Bool:
		return "bool(" + n + ")", "Boolean", "false", false
	case schema.Int16:
		def, typ, zero = unsigned("short", "ushort", "Short", "UShort", "0", "0u")
	case schema.Int32:
		def, typ, zero = unsigned("integer", "uinteger", "Int", "UInt", "0", "0u")
	case schema.Int64:
		def, typ, zero = unsigned("long", "ulong", "Long", "ULong", "0", "0u")
	case schema.Float32:
		return "float(" + n + ")", "Float", "0f", false
	case schema.Float64:
		return "double(" + n + ")", "Double", "0.0", false
	case schema.Decimal:
		p, sc := c.Precision, c.Scale
		if p <= 0 {
			p, sc = 38, 10 // used only for DDL
		}
		return fmt.Sprintf("decimal(%s, %d, %d)", n, p, max(sc, 0)), "java.math.BigDecimal", "java.math.BigDecimal.ZERO", false
	case schema.Bytes:
		if strings.Contains(strings.ToLower(c.DBType), "blob") {
			return "blob(" + n + ")", "ByteArray", "ByteArray(0)", true
		}
		return "binary(" + n + ")", "ByteArray", "ByteArray(0)", false
	case schema.Date:
		return "date(" + n + ")", "java.time.LocalDate", "java.time.LocalDate.EPOCH", false
	case schema.Time:
		return "time(" + n + ")", "java.time.LocalTime", "java.time.LocalTime.MIDNIGHT", false
	case schema.Timestamp:
		return "datetime(" + n + ")", "java.time.LocalDateTime", "java.time.LocalDateTime.MIN", false
	case schema.TimestampTZ:
		return "timestampWithTimeZone(" + n + ")", "java.time.OffsetDateTime", "java.time.OffsetDateTime.MIN", false
	case schema.UUID:
		if driver == schema.Postgres {
			return "javaUUID(" + n + ")", "java.util.UUID", "java.util.UUID(0, 0)", false
		}
		return "varchar(" + n + ", 36)", "String", `""`, false
	default: // text, json
		if c.Length > 0 && c.Length <= 65535 && strings.Contains(strings.ToLower(c.DBType), "char") {
			return fmt.Sprintf("varchar(%s, %d)", n, c.Length), "String", `""`, false
		}
		return "text(" + n + ")", "String", `""`, false
	}

	return def, typ, zero, false
}

var tpl = template.Must(template.New("kt").Funcs(template.FuncMap{
	"add": func(a, b int) int { return a + b },
	"get": func(c column, table string) string { // value of a column in a ResultRow
		v := "it[" + table + "." + c.Prop + "]"
		if c.Blob {
			if c.Nullable {
				return v + "?.bytes"
			}
			return v + ".bytes"
		}
		return v
	},
	"set": func(c column, table string) string { // assignment in an insert/update body
		v := "row." + c.Prop
		if c.Blob {
			if c.Nullable {
				v += "?.let { ExposedBlob(it) }"
			} else {
				v = "ExposedBlob(" + v + ")"
			}
		}
		return "it[" + table + "." + c.Prop + "] = " + v
	},
	"params": func(cols []column) string {
		list := make([]string, len(cols))
		for i, c := range cols {
			list[i] = c.Prop + ": " + c.Type
		}
		return strings.Join(list, ", ")
	},
	"match": func(cols []column, table string, row bool) string {
		list := make([]string, len(cols))
		for i, c := range cols {
			v := c.Prop
			if row {
				v = "row." + v
			}
			list[i] = "(" + table + "." + c.Prop + " eq " + v + ")"
		}
		return strings.Join(list, " and ")
	},
	"hasBlob": func(cols []column) bool {
		for _, c := range cols {
			if c.Blob {
				return true
			}
		}
		return false
	},
}).Parse(`// Generated by dbEngine generate_db -lang kotlin from {{.Driver}} {{if .View}}view{{else}}table{{end}} '{{.Name}}'. Do not edit.
@file:Suppress("unused", "RedundantVisibilityModifier")

package {{.Package}}

import org.jetbrains.exposed.v1.core.*
import org.jetbrains.exposed.v1.core.java.javaUUID
import org.jetbrains.exposed.v1.core.statements.api.ExposedBlob
import org.jetbrains.exposed.v1.javatime.*
import org.jetbrains.exposed.v1.jdbc.*
{{- if .OracleInsert}}
import org.jetbrains.exposed.v1.jdbc.transactions.TransactionManager
{{- end}}
{{$t := printf "%sTable" .Class}}
/** Exposed definition of {{if .View}}view{{else}}table{{end}} {{.Name}}.{{with .Comment}} {{.}}{{end}} */
public object {{$t}} : Table({{printf "%q" .DBName}}) {
{{- range .Columns}}
    /** {{.DBType}}{{if .Primary}}, primary key{{end}}{{if .AutoIncrement}}, auto increment{{end}}{{with .Comment}}: {{.}}{{end}} */
    public val {{.Prop}}: Column<{{.ColType}}> = {{.Def}}
{{- end}}
{{- if .Primary}}

    override val primaryKey: PrimaryKey = PrimaryKey({{range $i, $c := .Primary}}{{if $i}}, {{end}}{{$c.Prop}}{{end}})
{{- end}}
}

/** Row of {{if .View}}view{{else}}table{{end}} {{.Name}}. */
public data class {{.Class}}(
{{- range .Columns}}
    val {{.Prop}}: {{.Type}} = {{.Default}},
{{- end}}
)

/** Data access for {{.Name}}; call the functions inside an Exposed transaction { }. */
public object {{.Class}}Repository {
    /** Maps a result row. */
    public fun toRow(it: ResultRow): {{.Class}} = {{.Class}}(
{{- range .Columns}}
        {{.Prop}} = {{get . $t}},
{{- end}}
    )

    /** Returns all rows. */
    public fun selectAll(): List<{{.Class}}> = {{$t}}.selectAll().map(::toRow)

    /** Returns the rows matching where, e.g. select({{$t}}.{{(index .Columns 0).Prop}} eq ...). */
    public fun select(where: Op<Boolean>): List<{{.Class}}> = {{$t}}.selectAll().where(where).map(::toRow)
{{- if .Primary}}

    /** Returns the row with the primary key, or null. */
    public fun find({{params .Primary}}): {{.Class}}? =
        {{$t}}.selectAll().where { {{match .Primary $t false}} }.singleOrNull()?.let(::toRow)
{{- end}}
{{- if not .View}}
{{- if .OracleInsert}}

    private const val INSERT_SQL: String = {{printf "%q" .OracleInsert}}

    /** Inserts row and returns the new {{.AutoIncrement.Name}} (Oracle identity column, through JDBC). */
    public fun insert(row: {{.Class}}): {{.AutoIncrement.Type}} {
        val conn = TransactionManager.current().connection.connection as java.sql.Connection
        conn.prepareStatement(INSERT_SQL, arrayOf({{printf "%q" .OracleKey}})).use { st ->
{{- range $i, $c := .Writable}}
            st.setObject({{add $i 1}}, row.{{$c.Prop}})
{{- end}}
            st.executeUpdate()
            st.generatedKeys.use { keys ->
                check(keys.next()) { "no generated key" }
                return keys.getLong(1){{if ne .AutoIncrement.Type "Long"}}.to{{.AutoIncrement.Type}}(){{end}}
            }
        }
    }
{{- else if .AutoIncrement}}

    /** Inserts row and returns the new {{.AutoIncrement.Name}}. */
    public fun insert(row: {{.Class}}): {{.AutoIncrement.Type}} = {{$t}}.insert {
{{- range .Writable}}
        {{set . $t}}
{{- end}}
    } get {{$t}}.{{.AutoIncrement.Prop}}
{{- else}}

    /** Inserts row. */
    public fun insert(row: {{.Class}}) {
        {{$t}}.insert {
{{- range .Writable}}
            {{set . $t}}
{{- end}}
        }
    }
{{- end}}
{{- end}}
{{- if .CanUpdate}}

    /** Saves row by its primary key and returns the number of changed rows. */
    public fun update(row: {{.Class}}): Int = {{$t}}.update({ {{match .Primary $t true}} }) {
{{- range .NonKey}}
        {{set . $t}}
{{- end}}
    }
{{- end}}
{{- if .CanUpsert}}

    /** Inserts row, or updates the row with the same {{range $i, $c := .Conflict}}{{if $i}}, {{end}}{{$c.Name}}{{end}}. */
    public fun upsert(row: {{.Class}}) {
        {{$t}}.upsert({{if ne .Driver "mysql"}}{{range $i, $c := .Conflict}}{{if $i}}, {{end}}{{$t}}.{{$c.Prop}}{{end}}{{end}}) {
{{- range .Writable}}
            {{set . $t}}
{{- end}}
        }
    }
{{- end}}
{{- if and .Primary (not .View)}}

    /** Deletes the row with the primary key and returns the number of deleted rows. */
    public fun delete({{params .Primary}}): Int = {{$t}}.deleteWhere { {{match .Primary $t false}} }
{{- end}}
}
`))
