// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package schema

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqldb"
)

// FromDDL describes the tables a DDL script declares, without a database.
// driver is one of the family constants and says how type names are read.
//
// It understands CREATE TABLE (column types, NOT NULL, DEFAULT, PRIMARY KEY,
// UNIQUE, serial/identity/AUTO_INCREMENT/AUTOINCREMENT, MySQL COMMENT),
// CREATE UNIQUE INDEX, ALTER TABLE ... ADD [CONSTRAINT x] PRIMARY KEY/UNIQUE and
// COMMENT ON TABLE/COLUMN. Other statements (views, functions, inserts, ...)
// are skipped. Tables are sorted by name.
func FromDDL(script, driver, database string) (*Schema, error) {
	switch driver {
	case Postgres, MySQL, SQLite, Oracle:
	default:
		return nil, fmt.Errorf("unknown database %q", driver)
	}
	if driver == MySQL {
		script = backticksToQuotes(script)
	}

	p := ddlParser{driver: driver, tables: map[string]*ddlTable{}}
	for _, stmt := range dbEngine.SplitStatements(script) {
		if err := p.statement(stmt); err != nil {
			return nil, err
		}
	}
	if len(p.order) == 0 {
		return nil, fmt.Errorf("no CREATE TABLE statement found")
	}

	s := &Schema{Driver: driver, Database: database}
	for _, name := range p.order {
		s.Tables = append(s.Tables, p.tables[name].finish(driver))
	}
	sort.Slice(s.Tables, func(i, j int) bool { return s.Tables[i].Name < s.Tables[j].Name })

	return s, nil
}

type ddlColumn struct {
	name, define              string
	typ, full                 string // type without sizes / as declared, lower case
	array, unique, notNull    bool
	primary, auto, hasDefault bool
	size1, size2              int // (n) / (p,s): -1 when absent
	comment                   string
}

type ddlTable struct {
	name, comment string
	columns       []*ddlColumn
	primary       []string
	uniques       [][]string
}

type ddlParser struct {
	driver string
	tables map[string]*ddlTable
	order  []string
}

var (
	regUniqueIndex = regexp.MustCompile(`(?is)^create\s+unique\s+index\s+(?:concurrently\s+)?(?:if\s+not\s+exists\s+)?` +
		`(?:\S+\s+)?on\s+(?:only\s+)?(\S+?)\s*(?:using\s+\w+\s*)?\((.*)\)\s*(.*)$`)
	regAlterAdd = regexp.MustCompile(`(?is)^alter\s+table\s+(?:if\s+exists\s+)?(?:only\s+)?(\S+)\s+add\s+` +
		`(?:constraint\s+\S+\s+)?(primary\s+key|unique(?:\s+key|\s+index)?)\s*(?:\S+\s*)?\((.*)\)`)
	regAlterColumn = regexp.MustCompile(`(?is)^alter\s+table\s+(?:if\s+exists\s+)?(?:only\s+)?(\S+)\s+alter\s+(?:column\s+)?(\S+)\s+` +
		`(?:set\s+default\s+.*\bnextval\s*\(|add\s+generated\s.*\bidentity\b)`)
	regCommentOn = regexp.MustCompile(`(?is)^comment\s+on\s+(table|column)\s+(\S+)\s+is\s+'((?:[^']|'')*)'`)
	regKeyList   = regexp.MustCompile(`(?is)^(?:constraint\s+\S+\s+)?(primary\s+key|unique(?:\s+key|\s+index)?)\s*(?:[^\s(]+\s*)?\((.*)\)`)
	regMyComment = regexp.MustCompile(`(?is)\bcomment\s*=?\s*'((?:[^']|'')*)'`)
	regStrings   = regexp.MustCompile(`'(?:[^']|'')*'`)
	regAuto      = regexp.MustCompile(`(?i)\b(?:auto_increment|autoincrement|identity)\b`)
	regSpaces    = regexp.MustCompile(`\s*([(),])\s*`)
	regSizes     = regexp.MustCompile(`\(\s*(\d+|\*)?\s*(?:,\s*(-?\d+))?\s*\)`)
)

func (p *ddlParser) statement(stmt string) error {
	if def, ok := dbEngine.ParseCreateTable(stmt); ok {
		return p.createTable(def)
	}

	if m := regUniqueIndex.FindStringSubmatch(stmt); m != nil {
		if t := p.table(m[1]); t != nil && strings.TrimSpace(m[3]) == "" { // partial indexes can't be a conflict target
			if cols, ok := p.columnList(m[2]); ok {
				t.uniques = append(t.uniques, cols)
			}
		}
		return nil
	}

	if m := regAlterAdd.FindStringSubmatch(stmt); m != nil {
		t := p.table(m[1])
		if t == nil {
			return nil
		}
		return p.keyList(t, m[2], m[3])
	}

	if m := regAlterColumn.FindStringSubmatch(stmt); m != nil { // pg_dump writes serial and identity so
		if t := p.table(m[1]); t != nil {
			if c := t.column(p.ident(m[2])); c != nil {
				c.auto, c.hasDefault, c.notNull = true, true, true
			}
		}
		return nil
	}

	if m := regCommentOn.FindStringSubmatch(stmt); m != nil {
		text := strings.ReplaceAll(m[3], "''", "'")
		if strings.EqualFold(m[1], "table") {
			if t := p.table(m[2]); t != nil {
				t.comment = oneLine(text)
			}
			return nil
		}
		if i := strings.LastIndexByte(m[2], '.'); i > 0 {
			if t := p.table(m[2][:i]); t != nil {
				if c := t.column(p.ident(m[2][i+1:])); c != nil {
					c.comment = oneLine(text)
				}
			}
		}
	}

	return nil
}

func (p *ddlParser) createTable(def *dbEngine.CreateTableDDL) error {
	name := def.Name
	if p.driver == MySQL || p.driver == SQLite {
		name = def.Declared // their table names keep the declared case
	}
	if _, ok := p.tables[name]; ok {
		return fmt.Errorf("table %s is declared twice", name)
	}

	t := &ddlTable{name: name}
	if p.driver == MySQL {
		if m := regMyComment.FindStringSubmatch(def.Tail); m != nil {
			t.comment = oneLine(strings.ReplaceAll(m[1], "''", "'"))
		}
	}

	for _, cd := range def.Columns {
		if p.driver == MySQL && mysqlIndex(cd) {
			continue
		}
		c := p.column(cd)
		if t.column(c.name) != nil {
			return fmt.Errorf("table %s: column %s is declared twice", name, c.name)
		}
		t.columns = append(t.columns, c)
		if c.primary {
			t.primary = append(t.primary, c.name)
		}
		if c.unique {
			t.uniques = append(t.uniques, []string{c.name})
		}
	}
	if len(t.columns) == 0 {
		return fmt.Errorf("table %s has no columns", name)
	}

	for _, item := range def.Constraints {
		if m := regKeyList.FindStringSubmatch(item); m != nil {
			if err := p.keyList(t, m[1], m[2]); err != nil {
				return err
			}
		}
	}

	p.tables[name] = t
	p.order = append(p.order, name)

	return nil
}

// mysqlIndex reports a MySQL KEY/INDEX/FULLTEXT/SPATIAL element of CREATE
// TABLE, which the scanner returns as a column.
func mysqlIndex(cd dbEngine.ColumnDDL) bool {
	switch strings.ToLower(cd.Name) {
	case "key", "index", "fulltext", "spatial":
	default:
		return false
	}
	tokens := strings.Fields(cd.Define)

	return len(tokens) > 0 && (strings.HasPrefix(tokens[0], "(") || strings.HasPrefix(tokens[0], `"`) ||
		strings.EqualFold(tokens[0], "key") || strings.EqualFold(tokens[0], "index") ||
		len(tokens) > 1 && strings.HasPrefix(tokens[1], "("))
}

func (p *ddlParser) keyList(t *ddlTable, kind, list string) error {
	cols, ok := p.columnList(list)
	if !ok {
		return nil // expressions can't be a key of generated code
	}
	for _, name := range cols {
		if t.column(name) == nil {
			return fmt.Errorf("table %s: key column %s is not declared", t.name, name)
		}
	}

	if strings.HasPrefix(strings.ToLower(kind), "primary") {
		t.primary = cols
	} else {
		t.uniques = append(t.uniques, cols)
	}

	return nil
}

// columnList reads "a, b DESC, c(10)"; false when an element is an expression.
func (p *ddlParser) columnList(list string) ([]string, bool) {
	var cols []string
	for _, item := range dbEngine.SplitTopLevel(list, ',') {
		fields := strings.Fields(item)
		if len(fields) == 0 {
			continue
		}
		name := fields[0]
		if i := strings.IndexByte(name, '('); i > 0 && !strings.HasPrefix(name, `"`) { // MySQL prefix length
			name = name[:i]
		}
		if strings.ContainsAny(name, "()+-*/|'") {
			return nil, false
		}
		cols = append(cols, p.ident(name))
	}

	return cols, len(cols) > 0
}

func (p *ddlParser) table(raw string) *ddlTable {
	raw = strings.TrimSpace(raw)
	if strings.HasSuffix(raw, `"`) { // "schema"."Table"
		if i := strings.LastIndex(raw[:len(raw)-1], `"`); i > 0 && raw[i-1] == '.' {
			raw = raw[i:]
		}
	} else if i := strings.LastIndexByte(raw, '.'); i >= 0 {
		raw = raw[i+1:]
	}

	name := p.ident(raw)
	if t := p.tables[name]; t != nil {
		return t
	}
	for _, n := range p.order { // MySQL and SQLite names are case-insensitive
		if strings.EqualFold(n, name) {
			return p.tables[n]
		}
	}

	return nil
}

// ident unquotes a name; unquoted names are lower case in PostgreSQL and
// Oracle (as dbEngine reads them) and kept as written elsewhere.
func (p *ddlParser) ident(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) > 1 && strings.HasPrefix(raw, `"`) && strings.HasSuffix(raw, `"`) {
		return strings.ReplaceAll(raw[1:len(raw)-1], `""`, `"`)
	}
	if p.driver == Postgres || p.driver == Oracle {
		return strings.ToLower(raw)
	}

	return raw
}

func (t *ddlTable) column(name string) *ddlColumn {
	for _, c := range t.columns {
		if c.name == name {
			return c
		}
	}

	return nil
}

// type words that continue a type name: double precision, character varying,
// timestamp with time zone, int unsigned, long raw ...
var typeContinue = map[string]bool{
	"varying": true, "precision": true, "with": true, "without": true, "time": true, "zone": true,
	"local": true, "unsigned": true, "signed": true, "zerofill": true, "raw": true,
}

// words that start the constraints of a column declared without a type (SQLite)
var constraintStart = map[string]bool{
	"not": true, "null": true, "default": true, "primary": true, "unique": true, "references": true,
	"check": true, "constraint": true, "generated": true, "as": true, "collate": true,
}

func (p *ddlParser) column(cd dbEngine.ColumnDDL) *ddlColumn {
	c := &ddlColumn{name: p.ident(cd.Name), define: cd.Define, size1: -1, size2: -1}

	define := strings.Join(strings.Fields(cd.Define), " ")
	tokens := dbEngine.SplitTopLevel(define, ' ')
	n := 0
scan:
	for i, tok := range tokens {
		low := strings.ToLower(tok)
		word, _, _ := strings.Cut(low, "(") // varying(120)
		switch {
		case i == 0 && !constraintStart[low]:
		case i > 0 && (typeContinue[word] || strings.HasPrefix(tok, "(") || strings.HasPrefix(tok, "[")):
		default:
			break scan
		}
		n = i + 1
	}
	c.full = strings.ToLower(regSpaces.ReplaceAllString(strings.Join(tokens[:n], " "), "$1"))
	c.full = strings.ReplaceAll(c.full, ",", ", ")
	rest := strings.Join(tokens[n:], " ")

	typ := c.full
	for strings.HasSuffix(typ, "]") { // int[], text[3]
		if i := strings.LastIndexByte(typ, '['); i > 0 {
			typ, c.array = typ[:i], true
			continue
		}
		break
	}
	if m := regSizes.FindStringSubmatch(typ); m != nil {
		c.size1, c.size2 = atoi(m[1], -1), atoi(m[2], -1)
	}
	c.typ = strings.Join(strings.Fields(regSizes.ReplaceAllString(typ, " ")), " ")
	if i := strings.LastIndexByte(c.typ, '.'); i >= 0 { // public.mood
		c.typ = strings.Trim(c.typ[i+1:], `"`)
	}

	if m := regMyComment.FindStringSubmatch(rest); m != nil && p.driver == MySQL {
		c.comment = oneLine(strings.ReplaceAll(m[1], "''", "'"))
	}
	flags := " " + strings.ToLower(regStrings.ReplaceAllString(rest, "''")) + " "
	c.notNull = strings.Contains(flags, " not null ")
	c.primary = strings.Contains(flags, " primary key")
	c.unique = strings.Contains(flags, " unique") && !c.primary
	c.hasDefault = strings.Contains(flags, " default ")
	c.auto = regAuto.MatchString(flags) || p.driver == Postgres && strings.Contains(flags, "nextval(")
	switch c.typ {
	case "serial", "serial4", "bigserial", "serial8", "smallserial", "serial2":
		c.auto = p.driver == Postgres || p.driver == MySQL && c.typ == "serial"
		if p.driver == MySQL {
			c.notNull, c.unique = true, !c.primary
		}
	}

	return c
}

func atoi(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}

	return def
}

func (t *ddlTable) finish(driver string) Table {
	table := Table{Name: t.name, Comment: t.comment}
	for _, name := range t.primary {
		t.column(name).primary = true
	}
	for _, dc := range t.columns {
		c := Column{
			Name:          dc.name,
			DBType:        dc.full,
			Comment:       dc.comment,
			Primary:       dc.primary,
			Nullable:      !dc.notNull && !dc.primary && !dc.auto,
			AutoIncrement: dc.auto,
			HasDefault:    dc.hasDefault || dc.auto,
		}
		switch driver {
		case Postgres:
			ddlPostgresType(&c, dc)
		case MySQL:
			ddlMySQLType(&c, dc)
		case SQLite:
			ddlSQLiteType(&c, dc, len(t.primary))
		case Oracle:
			ddlOracleType(&c, dc)
		}
		table.Columns = append(table.Columns, c)
	}

	for i := range table.Columns {
		c := &table.Columns[i]
		if c.Primary {
			table.Primary = append(table.Primary, *c)
			if c.AutoIncrement {
				table.AutoIncrement = c
			}
		}
	}

	indexes := make(dbEngine.Indexes, 0, len(t.uniques))
	for _, cols := range t.uniques {
		indexes = append(indexes, &dbEngine.Index{Unique: true, Columns: cols})
	}
	table.Conflict = conflictTarget(table, indexes)

	return table
}

var postgresAliases = map[string]string{
	"int": "int4", "integer": "int4", "smallint": "int2", "bigint": "int8", "serial": "int4", "serial4": "int4",
	"bigserial": "int8", "serial8": "int8", "smallserial": "int2", "serial2": "int2", "boolean": "bool",
	"real": "float4", "double precision": "float8", "decimal": "numeric", "character varying": "varchar",
	"character": "bpchar", "char": "bpchar", "timestamp without time zone": "timestamp",
	"timestamp with time zone": "timestamptz", "time without time zone": "time", "time with time zone": "timetz",
}

func ddlPostgresType(c *Column, dc *ddlColumn) {
	udt := dc.typ
	if alias, ok := postgresAliases[udt]; ok {
		udt = alias
	}
	if udt == "float" { // float(p): p <= 24 is real
		udt = "float8"
		if dc.size1 > 0 && dc.size1 <= 24 {
			udt = "float4"
		}
	}
	if dc.array {
		udt = "_" + udt
	}
	postgresUDT(c, udt)

	switch strings.TrimPrefix(udt, "_") {
	case "varchar", "bpchar":
		c.Length = max(dc.size1, 0)
		if udt == "bpchar" && dc.size1 < 0 {
			c.Length = 1
		}
	case "numeric":
		c.Precision, c.Scale = max(dc.size1, 0), max(dc.size2, 0)
	}
}

func ddlMySQLType(c *Column, dc *ddlColumn) {
	base, _, _ := strings.Cut(dc.typ, " ")
	switch dc.typ {
	case "character varying":
		base = "varchar"
	case "character":
		base = "char"
	case "serial":
		base, dc.full = "bigint", "bigint unsigned"
	}
	info := sqldb.ColumnInfo{Type: base, FullType: strings.ReplaceAll(dc.full, " (", "(")}
	if base == "integer" {
		info.Type = "int"
	}
	mysqlType(c, info)
	switch base {
	case "varchar", "char", "varbinary", "binary":
		c.Length = max(dc.size1, 0)
	case "tinytext", "tinyblob":
		c.Length = 255
	case "text", "blob":
		c.Length = 65535
	case "mediumtext", "mediumblob":
		c.Length = 16777215
	case "longtext", "longblob":
		c.Length = 4294967295
	case "decimal", "numeric":
		c.Precision, c.Scale = max(dc.size1, 0), max(dc.size2, 0)
	}
}

func ddlSQLiteType(c *Column, dc *ddlColumn, primaryCount int) {
	sqliteType(c, sqldb.ColumnInfo{Type: dc.typ, FullType: dc.full})
	// a single INTEGER PRIMARY KEY is the rowid: it gets a value automatically
	if dc.typ == "integer" && dc.primary && primaryCount <= 1 {
		c.AutoIncrement, c.HasDefault = true, true
	}
	c.Length = max(dc.size1, 0) // as SQLite reports it for any type(n)
}

func ddlOracleType(c *Column, dc *ddlColumn) {
	info := sqldb.ColumnInfo{Type: dc.typ, FullType: dc.full, Precision: dc.size1, Scale: dc.size2,
		Primary: dc.primary, AutoIncrement: dc.auto}
	switch dc.typ {
	case "integer", "int", "smallint":
		info.Type, info.Precision, info.Scale = "number", -1, 0
	case "decimal", "numeric", "dec":
		info.Type = "number"
	case "number":
		if dc.size1 >= 0 && dc.size2 < 0 {
			info.Scale = 0 // number(p) has scale 0
		}
	case "double precision", "real":
		info.Type = "float"
	}
	oracleType(c, info)
	if strings.Contains(dc.typ, "char") {
		c.Length = max(dc.size1, 0)
	}
	if info.Type == "number" && info.Scale > 0 {
		c.Precision, c.Scale = info.Precision, info.Scale
	}
}

// backticksToQuotes turns MySQL `names` into "names" outside of 'strings'.
func backticksToQuotes(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inString := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '\'' && !inString:
			inString = true
		case ch == '\'' && inString:
			if i+1 < len(s) && s[i+1] == '\'' {
				b.WriteByte(ch)
				i++
			} else {
				inString = false
			}
		case ch == '\\' && inString && i+1 < len(s):
			b.WriteByte(ch)
			i++
			ch = s[i]
		case ch == '`' && !inString:
			ch = '"'
		}
		b.WriteByte(ch)
	}

	return b.String()
}
