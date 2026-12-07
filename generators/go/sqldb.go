// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package _go

import (
	"bytes"
	"go/types"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"text/template"
	"unicode"

	"github.com/iancoleman/strcase"
	"github.com/pkg/errors"

	"github.com/ruslanBik4/gotools/typesExt"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqldb"
)

// sqldbData is the template data of the generator for sqldb databases (MySQL, SQLite, Oracle).
type sqldbData struct {
	Package  string
	Driver   string // package name: mysql, sqlite, oracle
	Database string
	Tables   []sqldbTable
}

type sqldbTable struct {
	Package, Driver string
	Name, GoName    string
	Type, Comment   string
	Columns         []sqldbColumn
	Primary         []sqldbColumn
	Imports         []string
}

type sqldbColumn struct {
	Name, GoName, GoType, DBType, Comment string
	Primary, AutoIncrement                bool
}

func (c *Creator) isSQLDB() (*sqldb.Conn, bool) {
	conn, ok := c.Conn.(*sqldb.Conn)
	return conn, ok
}

func (c *Creator) packageName() string {
	name := path.Base(filepath.ToSlash(filepath.Clean(c.cfg.Dst)))
	name = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
	if name == "" || unicode.IsDigit(rune(name[0])) {
		return "db"
	}

	return name
}

func (c *Creator) sqldbData(conn *sqldb.Conn) sqldbData {
	data := sqldbData{Package: c.packageName(), Driver: conn.Driver().Name(), Database: c.Name}
	for _, name := range sortedNames(c.Tables) {
		data.Tables = append(data.Tables, sqldbTable{Name: name, GoName: strcase.ToCamel(name)})
	}

	return data
}

func sortedNames(tables map[string]dbEngine.Table) []string {
	names := make([]string, 0, len(tables))
	for name := range tables {
		names = append(names, name)
	}
	sort.Strings(names)

	return names
}

func (c *Creator) makeSQLDBDatabase(conn *sqldb.Conn) error {
	var buf bytes.Buffer
	if err := sqldbTemplates.ExecuteTemplate(&buf, "database", c.sqldbData(conn)); err != nil {
		return errors.Wrap(err, "database template")
	}

	return writeGoFile(path.Join(c.cfg.Dst, "database.go"), buf.Bytes())
}

func (c *Creator) makeSQLDBTable(conn *sqldb.Conn, table dbEngine.Table) error {
	t := sqldbTable{
		Package: c.packageName(),
		Driver:  conn.Driver().Name(),
		Name:    table.Name(),
		GoName:  strcase.ToCamel(table.Name()),
		Type:    "table",
		Comment: oneLine(table.Comment()),
	}
	if st, ok := table.(*sqldb.Table); ok {
		t.Type = st.Type()
	}

	imports := map[string]bool{}
	for _, col := range table.Columns() {
		goType, pkg := goTypeOf(col)
		if pkg != "" {
			imports[pkg] = true
		}
		sc := sqldbColumn{
			Name:          col.Name(),
			GoName:        fieldName(col.Name()),
			GoType:        goType,
			DBType:        col.Type(),
			Comment:       oneLine(col.Comment()),
			Primary:       col.Primary(),
			AutoIncrement: col.AutoIncrement(),
		}
		t.Columns = append(t.Columns, sc)
		if sc.Primary {
			t.Primary = append(t.Primary, sc)
		}
	}
	for pkg := range imports {
		t.Imports = append(t.Imports, pkg)
	}
	sort.Strings(t.Imports)

	var buf bytes.Buffer
	if err := sqldbTemplates.ExecuteTemplate(&buf, "table", t); err != nil {
		return errors.Wrap(err, "table template")
	}

	return writeGoFile(path.Join(c.cfg.Dst, table.Name()+".go"), buf.Bytes())
}

func fieldName(column string) string {
	name := strcase.ToCamel(column)
	if name == "" || !unicode.IsLetter(rune(name[0])) {
		name = "F" + name
	}

	return name
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// goTypeOf returns the Go type of a column and the package it needs.
func goTypeOf(col dbEngine.Column) (string, string) {
	nullable := col.IsNullable() && !col.Primary()
	switch k := col.BasicType(); k {
	case types.Bool:
		if nullable {
			return "sql.NullBool", "database/sql"
		}
		return "bool", ""
	case types.Int8, types.Int16, types.Uint8:
		if nullable {
			return "sql.NullInt16", "database/sql"
		}
		return map[types.BasicKind]string{types.Int8: "int8", types.Int16: "int16", types.Uint8: "uint8"}[k], ""
	case types.Int32, types.Uint16:
		if nullable {
			return "sql.NullInt32", "database/sql"
		}
		return map[types.BasicKind]string{types.Int32: "int32", types.Uint16: "uint16"}[k], ""
	case types.Int64, types.Int, types.Uint32, types.Uint64, types.Uint:
		if nullable {
			return "sql.NullInt64", "database/sql"
		}
		return map[types.BasicKind]string{types.Int64: "int64", types.Int: "int64", types.Uint32: "uint32",
			types.Uint64: "uint64", types.Uint: "uint64"}[k], ""
	case types.Float32, types.Float64:
		if nullable {
			return "sql.NullFloat64", "database/sql"
		}
		return map[types.BasicKind]string{types.Float32: "float32", types.Float64: "float64"}[k], ""
	case types.UnsafePointer:
		return "[]byte", "" // nil is NULL
	case typesExt.TStruct:
		if nullable {
			return "sql.NullTime", "database/sql"
		}
		return "time.Time", "time"
	default:
		if nullable {
			return "sql.NullString", "database/sql"
		}
		return "string", ""
	}
}

var sqldbTemplates = template.Must(template.New("sqldb").Parse(`
{{- define "header" -}}
// Code generated by dbEngine-gen-go. DO NOT EDIT.
// Copyright https://github.com/ruslanBik4
{{end}}

{{- define "database" -}}
{{template "header"}}
// Package {{.Package}} is the typed interface of the {{.Driver}} database '{{.Database}}'.
package {{.Package}}

import (
	"context"
	"time"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/{{.Driver}}"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqldb"
)

// Database is the {{.Driver}} database with typed tables.
type Database struct {
	*dbEngine.DB
	CreateAt time.Time
}

// NewDatabase opens the database with the settings in ctx (dbEngine.DB_SETTING).
// CfgDB.GetSchema must be set, so the tables are read.
func NewDatabase(ctx context.Context) (*Database, error) {
	db, err := dbEngine.NewDB(ctx, {{.Driver}}.NewConn())
	if err != nil {
		return nil, err
	}

	return &Database{DB: db, CreateAt: time.Now()}, nil
}

// SQLConn returns the database/sql connection (transactions, pool settings).
func (d *Database) SQLConn() *sqldb.Conn {
	return d.Conn.(*sqldb.Conn)
}
{{range .Tables}}
// New{{.GoName}} returns the typed table '{{.Name}}'.
func (d *Database) New{{.GoName}}(_ context.Context) (*{{.GoName}}, error) {
	return New{{.GoName}}(d.DB)
}
{{end}}
{{- end}}

{{- define "table" -}}
{{template "header"}}
package {{.Package}}

import (
	"context"
{{- if not .Primary}}
	"errors"
{{- end}}
{{- range .Imports}}
	"{{.}}"
{{- end}}

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqldb"
)

// {{.GoName}} implements operations for {{.Type}} '{{.Name}}'.
{{- if .Comment}}
// DB comment: '{{.Comment}}'
{{- end}}
type {{.GoName}} struct {
	*sqldb.Table
	Record *{{.GoName}}Fields
}

// New{{.GoName}} returns the table from a database opened with CfgDB.GetSchema.
func New{{.GoName}}(db *dbEngine.DB) (*{{.GoName}}, error) {
	table, ok := db.Tables["{{.Name}}"]
	if !ok {
		return nil, dbEngine.ErrNotFoundTable{Table: "{{.Name}}"}
	}

	return &{{.GoName}}{Table: table.(*sqldb.Table), Record: New{{.GoName}}Fields()}, nil
}

// {{.GoName}}Fields is one row of '{{.Name}}'.
type {{.GoName}}Fields struct {
{{- range .Columns}}
	{{.GoName}} {{.GoType}} ` + "`json:\"{{.Name}}\"`" + ` // {{.DBType}}{{if .Primary}}, primary key{{end}}{{if .AutoIncrement}}, auto increment{{end}}{{if .Comment}}: {{.Comment}}{{end}}
{{- end}}
}

// New{{.GoName}}Fields returns an empty record.
func New{{.GoName}}Fields() *{{.GoName}}Fields {
	return &{{.GoName}}Fields{}
}

// RefColValue returns a pointer to the field of column name, or nil.
func (r *{{.GoName}}Fields) RefColValue(name string) any {
	switch name {
{{- range .Columns}}
	case "{{.Name}}":
		return &r.{{.GoName}}
{{- end}}
	default:
		return nil
	}
}

// ColValue returns the value of column name, or nil.
func (r *{{.GoName}}Fields) ColValue(name string) any {
	switch name {
{{- range .Columns}}
	case "{{.Name}}":
		return r.{{.GoName}}
{{- end}}
	default:
		return nil
	}
}

// GetFields implements dbEngine.RowScanner.
func (r *{{.GoName}}Fields) GetFields(columns []dbEngine.Column) []any {
	fields := make([]any, len(columns))
	for i, col := range columns {
		fields[i] = r.RefColValue(col.Name())
	}

	return fields
}

// GetFields implements dbEngine.RowScanner with the table's Record.
func (t *{{.GoName}}) GetFields(columns []dbEngine.Column) []any {
	return t.Record.GetFields(columns)
}

// SelectSelfScanEach scans every selected row into Record and calls each.
func (t *{{.GoName}}) SelectSelfScanEach(ctx context.Context, each func(record *{{.GoName}}Fields) error,
	options ...dbEngine.BuildSqlOptions) error {
	return t.Table.SelectAndScanEach(ctx, func() error {
		if each != nil {
			return each(t.Record)
		}
		return nil
	}, t, options...)
}

// SelectAll returns the selected rows.
func (t *{{.GoName}}) SelectAll(ctx context.Context, options ...dbEngine.BuildSqlOptions) ([]*{{.GoName}}Fields, error) {
	res := make([]*{{.GoName}}Fields, 0)
	row := New{{.GoName}}Fields()
	err := t.Table.SelectAndScanEach(ctx, func() error {
		record := *row
		res = append(res, &record)
		return nil
	}, row, options...)
	if err != nil {
		return nil, err
	}

	return res, nil
}

// recordOptions returns Columns and Values of Record, without auto increment columns.
func (t *{{.GoName}}) recordOptions() []dbEngine.BuildSqlOptions {
	columns := make([]string, 0, len(t.Columns()))
	values := make([]any, 0, len(t.Columns()))
	for _, col := range t.Columns() {
		if col.AutoIncrement() {
			continue
		}
		columns = append(columns, col.Name())
		values = append(values, t.Record.ColValue(col.Name()))
	}

	return []dbEngine.BuildSqlOptions{dbEngine.Columns(columns...), dbEngine.Values(values...)}
}

// Insert adds a row described by options or, without options, Record.
// For an auto increment key it returns the new id.
func (t *{{.GoName}}) Insert(ctx context.Context, options ...dbEngine.BuildSqlOptions) (int64, error) {
	if len(options) == 0 {
		options = t.recordOptions()
	}

	return t.Table.Insert(ctx, options...)
}

// Upsert inserts or updates a row described by options or, without options, Record.
func (t *{{.GoName}}) Upsert(ctx context.Context, options ...dbEngine.BuildSqlOptions) (int64, error) {
	if len(options) == 0 {
		options = t.recordOptions()
	}

	return t.Table.Upsert(ctx, options...)
}

// Update changes rows described by options or, without options, the row of
// Record found by its primary key.
func (t *{{.GoName}}) Update(ctx context.Context, options ...dbEngine.BuildSqlOptions) (int64, error) {
	if len(options) > 0 {
		return t.Table.Update(ctx, options...)
	}
{{- if .Primary}}

	columns := make([]string, 0, len(t.Columns()))
	values := make([]any, 0, len(t.Columns())+{{len .Primary}})
	for _, col := range t.Columns() {
		if col.Primary() {
			continue
		}
		columns = append(columns, col.Name())
		values = append(values, t.Record.ColValue(col.Name()))
	}
	values = append(values{{range .Primary}}, t.Record.{{.GoName}}{{end}})

	return t.Table.Update(ctx,
		dbEngine.Columns(columns...),
		dbEngine.Where({{range $i, $c := .Primary}}{{if $i}}, {{end}}"{{$c.Name}}"{{end}}),
		dbEngine.Values(values...))
{{- else}}

	return 0, errors.New("{{.Name}} has no primary key: call Update with options")
{{- end}}
}

{{- end}}
`))
