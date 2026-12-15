// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package design imports database designs written in the formats of design
// tools — DBML (dbdiagram.io, dbdocs, ChartDB), Mermaid erDiagram, Prisma
// schema, D2 sql_table diagrams, draw.io (diagrams.net) Entity Relation
// shapes, PlantUML IE diagrams and the schemas of OpenAPI / Swagger
// documents — and writes the CREATE TABLE DDL
// that builds the database on PostgreSQL, MySQL/MariaDB, SQLite or Oracle,
// each with its own types: serial and enums on PostgreSQL, AUTO_INCREMENT and
// ENUM on MySQL, identity columns and CHECK constraints on Oracle, and so on.
//
// The DDL is the start of the dbEngine flow: apply it to a database (or put
// the PostgreSQL files into cfg/DB for dbEngine migrations), then generate
// code from the database or straight from the DDL with schema.FromDDL.
//
// Tools that export SQL (DrawSQL, MySQL Workbench, ChartDB, DBeaver) need no
// import: schema.FromDDL reads their DDL as it is.
package design

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// Model is a database design, independent of the format it was written in.
type Model struct {
	Database string // database the design names (DBML Project, Prisma datasource), schema family or ""
	Note     string
	Tables   []*Table
	Enums    []*Enum
	Refs     []*Ref
}

// Enum is a named list of values.
type Enum struct {
	Name   string
	Values []string
}

// Table of a design.
type Table struct {
	Name, Note string
	Columns    []*Column
	Primary    []string // composite primary key declared on the table; single keys are Column.PK
	Indexes    []*Index
}

// Column of a design. Type is the type as written: "varchar(100)", "int[]",
// "Decimal", "job_status" ...
type Column struct {
	Name, Type, Note string
	PK, Unique       bool
	NotNull          bool
	Increment        bool
	Default          *Default
}

// DefaultKind says how to write a default value.
type DefaultKind int

// Kinds of default values.
const (
	DefaultString DefaultKind = iota // 'text'
	DefaultNumber                    // 42, 3.5
	DefaultBool                      // true, false
	DefaultNull                      // NULL
	DefaultNow                       // the current timestamp
	DefaultExpr                      // an SQL expression, written as it is
	DefaultUUID                      // a new random UUID, where the database can make one
)

// Default value of a column.
type Default struct {
	Kind  DefaultKind
	Value string
}

// Index of a table.
type Index struct {
	Name    string
	Columns []string
	Unique  bool
}

// Ref is a foreign key: Table(Columns) references RefTable(RefColumns).
type Ref struct {
	Name               string
	Table              string
	Columns            []string
	RefTable           string
	RefColumns         []string
	OnDelete, OnUpdate string // "cascade", "set null", "restrict", "no action", "set default" or ""
}

// Table returns the table named name (case-insensitively), or nil.
func (m *Model) Table(name string) *Table {
	for _, t := range m.Tables {
		if t.Name == name {
			return t
		}
	}
	for _, t := range m.Tables {
		if strings.EqualFold(t.Name, name) {
			return t
		}
	}

	return nil
}

// Enum returns the enum named name, or nil.
func (m *Model) Enum(name string) *Enum {
	for _, e := range m.Enums {
		if strings.EqualFold(e.Name, name) {
			return e
		}
	}

	return nil
}

// Column returns the column named name (case-insensitively), or nil.
func (t *Table) Column(name string) *Column {
	for _, c := range t.Columns {
		if c.Name == name {
			return c
		}
	}
	for _, c := range t.Columns {
		if strings.EqualFold(c.Name, name) {
			return c
		}
	}

	return nil
}

// PrimaryKey returns the primary key columns.
func (t *Table) PrimaryKey() []string {
	if len(t.Primary) > 0 {
		return t.Primary
	}
	var pk []string
	for _, c := range t.Columns {
		if c.PK {
			pk = append(pk, c.Name)
		}
	}

	return pk
}

// Formats of design files.
const (
	DBML    = "dbml"
	Mermaid = "mermaid"
	Prisma  = "prisma"
	D2      = "d2"
	Drawio  = "drawio"
	// PlantUML is an IE diagram of PlantUML
	PlantUML = "plantuml"
	// OpenAPI is the data model (components.schemas, Swagger definitions) of an OpenAPI document
	OpenAPI = "openapi"
)

// Formats are the formats Parse reads.
var Formats = []string{DBML, Mermaid, Prisma, D2, Drawio, PlantUML, OpenAPI}

// NormalizeFormat is the format of a name or a file extension a user may
// write for it ("mmd", "draw.io", "puml", "swagger"), or "" for an unknown one.
func NormalizeFormat(format string) string {
	switch f := strings.ToLower(strings.TrimSpace(format)); f {
	case DBML, Mermaid, Prisma, D2, Drawio, PlantUML, OpenAPI:
		return f
	case "mmd", "erdiagram":
		return Mermaid
	case "draw.io", "diagrams.net", "mxfile":
		return Drawio
	case "puml", "pu", "iuml", "plantuml-ie", "ie":
		return PlantUML
	case "swagger", "oas", "openapi3":
		return OpenAPI
	}

	return ""
}

// Parse reads a design in format (see Formats and NormalizeFormat).
func Parse(format, src string) (*Model, error) {
	var (
		m   *Model
		err error
	)
	switch NormalizeFormat(format) {
	case DBML:
		m, err = ParseDBML(src)
	case Mermaid:
		m, err = ParseMermaid(src)
	case Prisma:
		m, err = ParsePrisma(src)
	case D2:
		m, err = ParseD2(src)
	case Drawio:
		m, err = ParseDrawio(src)
	case PlantUML:
		m, err = ParsePlantUML(src)
	case OpenAPI:
		m, err = ParseOpenAPI(src)
	default:
		return nil, fmt.Errorf("unknown design format %q: use %s", format, strings.Join(Formats, ", "))
	}
	if err != nil {
		return nil, err
	}

	return m, m.check()
}

// Detect guesses the format from the file name, then from the content.
func Detect(fileName, src string) string {
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".dbml":
		return DBML
	case ".mmd", ".mermaid":
		return Mermaid
	case ".prisma":
		return Prisma
	case ".d2":
		return D2
	case ".drawio":
		return Drawio
	case ".puml", ".plantuml", ".pu", ".iuml":
		return PlantUML
	}
	head := strings.TrimSpace(src)
	switch {
	case strings.HasPrefix(head, "<mxfile") || strings.HasPrefix(head, "<mxGraphModel") ||
		strings.HasPrefix(head, "<?xml") && strings.Contains(head[:min(len(head), 500)], "<mxfile"):
		return Drawio
	case regexp.MustCompile(`(?m)^\s*@startuml\b`).MatchString(src):
		return PlantUML
	case regexp.MustCompile(`(?m)^\s*"?(openapi|swagger)"?\s*:\s*"?\d`).MatchString(src):
		return OpenAPI
	}
	switch {
	case regexp.MustCompile(`(?m)^\s*erDiagram\b`).MatchString(src):
		return Mermaid
	case regexp.MustCompile(`(?m)^\s*model\s+\w+\s*\{`).MatchString(src):
		return Prisma
	case regexp.MustCompile(`(?im)^\s*table\s+[\w."]+.*\{`).MatchString(src):
		return DBML
	case strings.Contains(src, "sql_table"):
		return D2
	}

	return ""
}

// check verifies names and references.
func (m *Model) check() error {
	if len(m.Tables) == 0 {
		return fmt.Errorf("the design has no tables")
	}
	seen := map[string]bool{}
	for _, t := range m.Tables {
		key := strings.ToLower(t.Name)
		if seen[key] {
			return fmt.Errorf("table %s is declared twice", t.Name)
		}
		seen[key] = true
		if len(t.Columns) == 0 {
			return fmt.Errorf("table %s has no columns", t.Name)
		}
		cols := map[string]bool{}
		for _, c := range t.Columns {
			if cols[strings.ToLower(c.Name)] {
				return fmt.Errorf("table %s: column %s is declared twice", t.Name, c.Name)
			}
			cols[strings.ToLower(c.Name)] = true
		}
		for _, name := range t.Primary {
			if t.Column(name) == nil {
				return fmt.Errorf("table %s: primary key column %s is not declared", t.Name, name)
			}
		}
		for _, ix := range t.Indexes {
			for _, name := range ix.Columns {
				if t.Column(name) == nil {
					return fmt.Errorf("table %s: index column %s is not declared", t.Name, name)
				}
			}
		}
	}
	for _, r := range m.Refs {
		from, to := m.Table(r.Table), m.Table(r.RefTable)
		if from == nil || to == nil {
			return fmt.Errorf("reference %s -> %s: unknown table", r.Table, r.RefTable)
		}
		if len(r.Columns) != len(r.RefColumns) || len(r.Columns) == 0 {
			return fmt.Errorf("reference %s -> %s: column lists differ", r.Table, r.RefTable)
		}
		for i := range r.Columns {
			if from.Column(r.Columns[i]) == nil || to.Column(r.RefColumns[i]) == nil {
				return fmt.Errorf("reference %s.%s -> %s.%s: unknown column", r.Table, r.Columns[i], r.RefTable, r.RefColumns[i])
			}
		}
	}

	return nil
}

// sqlType is a design type in database-neutral terms.
type sqlType struct {
	typ       schema.Type
	length    int // text length, 0 = unlimited
	prec      int
	scale     int
	array     bool
	enum      *Enum
	raw       string // a type dbEngine does not know: written as it is
	increment bool   // serial types
	fixedChar bool
}

var regTypeArgs = regexp.MustCompile(`^\s*([^(\[]+?)\s*(?:\(\s*(\d+|max)?\s*(?:,\s*(\d+))?\s*\))?\s*((?:\[\s*\])*)\s*$`)

var typeWords = map[string]schema.Type{
	"text": schema.Text, "string": schema.Text, "str": schema.Text, "varchar": schema.Text, "character varying": schema.Text,
	"char": schema.Text, "character": schema.Text, "nvarchar": schema.Text, "nchar": schema.Text, "citext": schema.Text,
	"clob": schema.Text, "longtext": schema.Text, "mediumtext": schema.Text, "tinytext": schema.Text, "varchar2": schema.Text,
	"nvarchar2": schema.Text, "ntext": schema.Text,
	"int": schema.Int32, "integer": schema.Int32, "int4": schema.Int32, "mediumint": schema.Int32, "serial": schema.Int32,
	"smallint": schema.Int16, "int2": schema.Int16, "tinyint": schema.Int16, "short": schema.Int16, "smallserial": schema.Int16,
	"bigint": schema.Int64, "int8": schema.Int64, "long": schema.Int64, "biginteger": schema.Int64, "bigserial": schema.Int64,
	"bool": schema.Bool, "boolean": schema.Bool, "bit": schema.Bool,
	"real": schema.Float32, "float4": schema.Float32,
	"float": schema.Float64, "double": schema.Float64, "double precision": schema.Float64, "float8": schema.Float64,
	"decimal": schema.Decimal, "numeric": schema.Decimal, "money": schema.Decimal, "number": schema.Decimal,
	"date": schema.Date,
	"time": schema.Time, "timetz": schema.Time, "time without time zone": schema.Time,
	"datetime": schema.Timestamp, "timestamp": schema.Timestamp, "datetime2": schema.Timestamp,
	"timestamp without time zone": schema.Timestamp, "smalldatetime": schema.Timestamp,
	"timestamptz": schema.TimestampTZ, "timestamp with time zone": schema.TimestampTZ, "datetimeoffset": schema.TimestampTZ,
	"json": schema.JSON, "jsonb": schema.JSON,
	"uuid": schema.UUID, "guid": schema.UUID, "uniqueidentifier": schema.UUID,
	"bytea": schema.Bytes, "blob": schema.Bytes, "binary": schema.Bytes, "varbinary": schema.Bytes, "bytes": schema.Bytes,
	"longblob": schema.Bytes, "mediumblob": schema.Bytes, "image": schema.Bytes, "raw": schema.Bytes,
}

// resolve reads a design type.
func (m *Model) resolve(written string) sqlType {
	match := regTypeArgs.FindStringSubmatch(strings.ToLower(written))
	if match == nil {
		return sqlType{raw: written}
	}
	base := strings.Join(strings.Fields(match[1]), " ")
	st := sqlType{array: match[4] != ""}
	st.length, _ = strconv.Atoi(match[2])
	st.prec, st.scale = st.length, atoi(match[3])

	if e := m.Enum(base); e != nil {
		st.enum = e
		return st
	}
	t, ok := typeWords[base]
	if !ok {
		st.raw = written
		return st
	}
	st.typ = t
	st.increment = strings.HasSuffix(base, "serial")
	st.fixedChar = base == "char" || base == "character" || base == "nchar"
	if t != schema.Text && t != schema.Decimal {
		st.length = 0
	}
	if t == schema.Decimal && base == "number" && match[2] == "" {
		st.typ = schema.Float64 // a bare Oracle NUMBER
	}
	if t == schema.Decimal && match[2] != "" && match[3] == "" && base == "number" {
		st.typ = schema.Int64 // NUMBER(p): an integer
		if st.prec <= 9 {
			st.typ = schema.Int32
		}
	}

	return st
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// isInteger reports an integer type.
func (st sqlType) isInteger() bool {
	return st.enum == nil && st.raw == "" && (st.typ == schema.Int16 || st.typ == schema.Int32 || st.typ == schema.Int64)
}

// junction adds the table of a many-to-many reference between a and b.
func (m *Model) junction(name string, a *Table, aCols []string, b *Table, bCols []string) error {
	if name == "" {
		name = a.Name + "_" + b.Name
	}
	if m.Table(name) != nil {
		return nil // declared in the design
	}
	j := &Table{Name: name}
	add := func(t *Table, cols []string, prefix string) ([]string, error) {
		var names []string
		for _, col := range cols {
			c := t.Column(col)
			if c == nil {
				return nil, fmt.Errorf("reference to %s.%s: unknown column", t.Name, col)
			}
			name := prefix + "_" + c.Name
			j.Columns = append(j.Columns, &Column{Name: name, Type: plainType(m, c.Type), NotNull: true})
			names = append(names, name)
		}
		return names, nil
	}
	if len(aCols) == 0 {
		aCols = a.PrimaryKey()
	}
	if len(bCols) == 0 {
		bCols = b.PrimaryKey()
	}
	if len(aCols) == 0 || len(bCols) == 0 {
		return fmt.Errorf("many-to-many %s - %s: both tables need a primary key", a.Name, b.Name)
	}
	ca, err := add(a, aCols, a.Name)
	if err != nil {
		return err
	}
	prefix := b.Name
	if a == b {
		prefix = "related"
	}
	cb, err := add(b, bCols, prefix)
	if err != nil {
		return err
	}
	j.Primary = append(append([]string{}, ca...), cb...)
	m.Tables = append(m.Tables, j)
	m.Refs = append(m.Refs,
		&Ref{Table: j.Name, Columns: ca, RefTable: a.Name, RefColumns: aCols, OnDelete: "cascade"},
		&Ref{Table: j.Name, Columns: cb, RefTable: b.Name, RefColumns: bCols, OnDelete: "cascade"})

	return nil
}

// serialID makes a single integer primary key named id auto-increment: the
// convention of the formats that cannot say so (Mermaid, D2).
func (m *Model) serialID(t *Table) {
	pk := t.PrimaryKey()
	if len(pk) != 1 || !strings.EqualFold(pk[0], "id") {
		return
	}
	if c := t.Column(pk[0]); m.resolve(c.Type).isInteger() {
		c.Increment = true
	}
}
