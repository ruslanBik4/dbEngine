// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package design

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// Kinds of statements.
const (
	KindType    = "type"    // CREATE TYPE (PostgreSQL enums)
	KindTable   = "table"   // CREATE TABLE
	KindIndex   = "index"   // CREATE INDEX
	KindComment = "comment" // COMMENT ON
	KindForeign = "foreign" // ALTER TABLE ... ADD CONSTRAINT ... FOREIGN KEY, for cycles of references
)

// Statement of the DDL.
type Statement struct {
	Kind  string
	Table string // the table (or the type) the statement is about
	SQL   string // without the closing semicolon
}

// Drivers the DDL is written for.
var Drivers = []string{schema.Postgres, schema.MySQL, schema.SQLite, schema.Oracle}

// Driver returns the dbEngine driver for a database name used by design tools:
// "PostgreSQL", "postgresql", "MySQL", "mariadb", "sqlite", "Oracle" ...
func Driver(database string) string {
	switch low := strings.ToLower(strings.TrimSpace(database)); {
	case strings.HasPrefix(low, "postgres"), low == "pg", low == "cockroachdb":
		return schema.Postgres
	case low == "mysql", low == "mariadb":
		return schema.MySQL
	case strings.HasPrefix(low, "sqlite"):
		return schema.SQLite
	case strings.HasPrefix(low, "oracle"):
		return schema.Oracle
	}

	return ""
}

// DDL returns the script that creates the design on driver's database.
func (m *Model) DDL(driver string) (string, error) {
	stmts, err := m.Statements(driver)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for i, st := range stmts {
		if i > 0 {
			b.WriteString("\n")
			if st.Kind == KindTable || st.Kind == KindType || stmts[i-1].Kind == KindTable {
				b.WriteString("\n")
			}
		}
		b.WriteString(st.SQL)
		b.WriteString(";")
	}
	b.WriteString("\n")

	return b.String(), nil
}

// MigrationFiles returns the PostgreSQL DDL in the layout of dbEngine migrations:
// "types/<enum>.ddl" and "table/<table>.ddl", to put under cfg/DB.
func (m *Model) MigrationFiles() (map[string]string, error) {
	stmts, err := m.Statements(schema.Postgres)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, st := range stmts {
		name := path.Join("table", fileName(st.Table)+".ddl")
		if st.Kind == KindType {
			name = path.Join("types", fileName(st.Table)+".ddl")
		}
		files[name] += st.SQL + ";\n"
	}

	return files, nil
}

func fileName(name string) string {
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r == 0 {
			return '_'
		}
		return r
	}, name)
}

// Statements returns the DDL statements in the order to execute them.
func (m *Model) Statements(driver string) ([]Statement, error) {
	if !slices.Contains(Drivers, driver) {
		return nil, fmt.Errorf("unknown driver %q: use one of %s", driver, strings.Join(Drivers, ", "))
	}
	if err := m.check(); err != nil {
		return nil, err
	}
	w := &writer{m: m, driver: driver}
	if err := w.checkNames(); err != nil {
		return nil, err
	}

	var out []Statement
	if driver == schema.Postgres {
		for _, e := range m.Enums {
			out = append(out, Statement{KindType, e.Name,
				fmt.Sprintf("CREATE TYPE %s AS ENUM (%s)", w.ident(e.Name), quoteList(e.Values))})
		}
	}

	order, back := m.order()
	if driver == schema.SQLite { // SQLite checks references when rows change: all stay inline
		back = nil
	}
	for _, t := range order {
		out = append(out, w.table(t, back)...)
	}
	for _, r := range m.Refs {
		if back[r] {
			out = append(out, Statement{KindForeign, r.RefTable,
				fmt.Sprintf("ALTER TABLE %s ADD %s", w.ident(r.Table), w.foreignKey(r))})
		}
	}

	return out, nil
}

// order sorts the tables so that every table follows the tables it references.
// References that close a cycle are returned as back.
func (m *Model) order() ([]*Table, map[*Ref]bool) {
	const (
		todo = iota
		active
		done
	)
	state := map[*Table]int{}
	back := map[*Ref]bool{}
	var order []*Table
	var visit func(t *Table)
	visit = func(t *Table) {
		state[t] = active
		for _, r := range m.Refs {
			if m.Table(r.Table) != t {
				continue
			}
			to := m.Table(r.RefTable)
			switch {
			case to == t:
			case state[to] == active:
				back[r] = true
			case state[to] == todo:
				visit(to)
			}
		}
		state[t] = done
		order = append(order, t)
	}
	for _, t := range m.Tables {
		if state[t] == todo {
			visit(t)
		}
	}

	return order, back
}

type writer struct {
	m      *Model
	driver string
}

// longest names of the databases
var nameLimits = map[string]int{schema.Postgres: 63, schema.MySQL: 64, schema.SQLite: 1 << 10, schema.Oracle: 128}

var regSimple = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// words that must be quoted in one of the databases
var reserved = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`access add all alter analyse analyze and any array as asc audit authorization
		between binary both by case cast char check cluster collate column comment compress connect constraint
		create cross current current_date current_time current_timestamp current_user date decimal default
		deferrable delete desc distinct do drop else end except exclusive exists fetch file float for foreign
		freeze from full grant group having identified ilike immediate in increment index initial initially inner
		insert integer intersect interval into is isnull join key keys lateral leading left level like limit
		localtime localtimestamp lock long match maxextents minus mode modify natural noaudit nocompress not
		notnull nowait null number of offline offset on online only option or order outer overlaps pctfree
		placing primary prior public range raw read references rename resource returning revoke right row rowid
		rownum rows select session session_user set share similar size smallint some start successful synonym
		sysdate table tablesample then to trailing trigger true false uid union unique update usage user using
		validate values varchar varchar2 variadic verbose view when whenever where window with`) {
		reserved[w] = true
	}
}

// ident writes a name, quoted when it has to be.
func (w *writer) ident(name string) string {
	plain := regSimple.MatchString(name) && !reserved[strings.ToLower(name)]
	switch w.driver {
	case schema.Postgres:
		plain = plain && name == strings.ToLower(name)
	case schema.MySQL:
		if plain {
			return name
		}
		return "`" + strings.ReplaceAll(name, "`", "``") + "`"
	case schema.Oracle:
		if !plain && regSimple.MatchString(name) { // a reserved word: quoted as Oracle stores unquoted names
			return `"` + strings.ToUpper(name) + `"`
		}
	}
	if plain {
		return name
	}

	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// constraintName makes a name of a constraint or an index that fits the database.
func (w *writer) constraintName(parts ...string) string {
	name := strings.Join(parts, "_")
	if limit := nameLimits[w.driver]; len(name) > limit {
		sum := sha1.Sum([]byte(name))
		name = name[:limit-9] + "_" + hex.EncodeToString(sum[:4])
	}

	return name
}

func (w *writer) list(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = w.ident(n)
	}

	return strings.Join(quoted, ", ")
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func quoteList(values []string) string {
	q := make([]string, len(values))
	for i, v := range values {
		q[i] = quote(v)
	}

	return strings.Join(q, ", ")
}

// table writes CREATE TABLE and the statements that follow it.
func (w *writer) table(t *Table, back map[*Ref]bool) []Statement {
	pk := t.PrimaryKey()
	keyed := w.keyed(t)
	var lines []string
	for _, c := range t.Columns {
		if w.driver == schema.SQLite && c.Note != "" {
			lines = append(lines, "-- "+oneLine(c.Note))
		}
		lines = append(lines, w.column(t, c, len(pk) == 1 && strings.EqualFold(pk[0], c.Name), keyed[strings.ToLower(c.Name)]))
	}
	if len(pk) > 1 {
		lines = append(lines, "PRIMARY KEY ("+w.list(pk)+")")
	}
	var indexes []Statement
	for _, ix := range t.Indexes {
		switch {
		case ix.Unique && !sameColumns(ix.Columns, pk):
			c := ""
			if ix.Name != "" {
				c = "CONSTRAINT " + w.ident(ix.Name) + " "
			}
			lines = append(lines, c+"UNIQUE ("+w.list(ix.Columns)+")")
		case !ix.Unique && !w.covered(t, ix.Columns):
			name := ix.Name
			if name == "" {
				name = w.constraintName(append(append([]string{t.Name}, ix.Columns...), "idx")...)
			}
			indexes = append(indexes, Statement{KindIndex, t.Name,
				fmt.Sprintf("CREATE INDEX %s ON %s (%s)", w.ident(name), w.ident(t.Name), w.list(ix.Columns))})
		}
	}
	for _, r := range w.m.Refs {
		if w.m.Table(r.Table) == t && !back[r] {
			lines = append(lines, w.foreignKey(r))
		}
	}

	var b strings.Builder
	if w.driver == schema.SQLite && t.Note != "" {
		b.WriteString("-- " + oneLine(t.Note) + "\n")
	}
	b.WriteString("CREATE TABLE " + w.ident(t.Name) + " (\n")
	last := len(lines) - 1
	for last > 0 && strings.HasPrefix(lines[last], "-- ") {
		last--
	}
	for i, line := range lines {
		b.WriteString("    " + line)
		if i < last && !strings.HasPrefix(line, "-- ") {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString(")")
	if w.driver == schema.MySQL && t.Note != "" {
		b.WriteString(" COMMENT=" + quote(oneLine(t.Note)))
	}

	out := append([]Statement{{KindTable, t.Name, b.String()}}, indexes...)
	if w.driver == schema.Postgres || w.driver == schema.Oracle {
		if t.Note != "" {
			out = append(out, Statement{KindComment, t.Name,
				fmt.Sprintf("COMMENT ON TABLE %s IS %s", w.ident(t.Name), quote(oneLine(t.Note)))})
		}
		for _, c := range t.Columns {
			if c.Note != "" {
				out = append(out, Statement{KindComment, t.Name,
					fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s", w.ident(t.Name), w.ident(c.Name), quote(oneLine(c.Note)))})
			}
		}
	}

	return out
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func sameColumns(a, b []string) bool {
	return len(a) == len(b) && slices.EqualFunc(a, b, strings.EqualFold)
}

// covered reports columns that the primary key or a unique key already indexes in the same order.
func (w *writer) covered(t *Table, cols []string) bool {
	if sameColumns(cols, t.PrimaryKey()) {
		return true
	}
	for _, ix := range t.Indexes {
		if ix.Unique && sameColumns(cols, ix.Columns) {
			return true
		}
	}
	if len(cols) == 1 {
		if c := t.Column(cols[0]); c != nil && c.Unique {
			return true
		}
	}

	return false
}

// keyed returns the columns used in keys, indexes and references: MySQL and
// Oracle need a bounded type for them.
func (w *writer) keyed(t *Table) map[string]bool {
	keyed := map[string]bool{}
	add := func(cols []string) {
		for _, c := range cols {
			keyed[strings.ToLower(c)] = true
		}
	}
	add(t.PrimaryKey())
	for _, c := range t.Columns {
		if c.Unique {
			add([]string{c.Name})
		}
	}
	for _, ix := range t.Indexes {
		add(ix.Columns)
	}
	for _, r := range w.m.Refs {
		if w.m.Table(r.Table) == t {
			add(r.Columns)
		}
		if w.m.Table(r.RefTable) == t {
			add(r.RefColumns)
		}
	}

	return keyed
}

// referenced returns the column a single-column reference of c points to.
func (w *writer) referenced(t *Table, c *Column) (*Table, *Column) {
	for _, r := range w.m.Refs {
		if w.m.Table(r.Table) == t && len(r.Columns) == 1 && strings.EqualFold(r.Columns[0], c.Name) {
			to := w.m.Table(r.RefTable)
			return to, to.Column(r.RefColumns[0])
		}
	}

	return nil, nil
}

// column writes the definition of a column.
func (w *writer) column(t *Table, c *Column, pk, keyed bool) string {
	st := w.m.resolve(c.Type)
	increment := (c.Increment || st.increment) && st.isInteger() && !st.array
	if !increment {
		st.increment = false
	}
	// a reference has the type of the referenced key: MySQL refuses int -> bigint
	if rt, rc := w.referenced(t, c); rc != nil && rc != c && st.isInteger() {
		if target := w.m.resolve(rc.Type); target.isInteger() && !target.array {
			st.typ = target.typ
		}
		if referenced := w.keyed(rt); referenced[strings.ToLower(rc.Name)] {
			keyed = true
		}
	}

	typ := w.typeName(c, st, pk, keyed, increment)
	parts := []string{w.ident(c.Name), typ}
	if increment {
		switch w.driver {
		case schema.MySQL:
			parts = append(parts, "NOT NULL", "AUTO_INCREMENT")
		case schema.Oracle:
			parts = append(parts, "GENERATED BY DEFAULT ON NULL AS IDENTITY")
		}
	}
	if def := w.defaultValue(c, st, typ); def != "" && !increment {
		parts = append(parts, "DEFAULT "+def)
	}
	if c.NotNull && !pk && !(increment && w.driver == schema.MySQL) {
		parts = append(parts, "NOT NULL")
	}
	if pk {
		parts = append(parts, "PRIMARY KEY")
	} else if c.Unique {
		parts = append(parts, "UNIQUE")
	}
	if st.enum != nil && !st.array && (w.driver == schema.SQLite || w.driver == schema.Oracle) {
		parts = append(parts, fmt.Sprintf("CHECK (%s IN (%s))", w.ident(c.Name), quoteList(st.enum.Values)))
	}
	if w.driver == schema.MySQL && c.Note != "" {
		parts = append(parts, "COMMENT "+quote(oneLine(c.Note)))
	}

	return strings.Join(parts, " ")
}

// typeName writes the type of a column in the database.
func (w *writer) typeName(c *Column, st sqlType, pk, keyed, increment bool) string {
	switch {
	case st.raw != "":
		return st.raw
	case st.array:
		switch w.driver {
		case schema.Postgres:
			st.array = false
			return w.typeName(c, st, false, false, false) + "[]"
		case schema.Oracle:
			return "JSON"
		default:
			return "json"
		}
	case st.enum != nil:
		switch w.driver {
		case schema.Postgres:
			return w.ident(st.enum.Name)
		case schema.MySQL:
			return "ENUM(" + quoteList(st.enum.Values) + ")"
		case schema.Oracle:
			longest := 1
			for _, v := range st.enum.Values {
				longest = max(longest, len(v))
			}
			return "VARCHAR2(" + strconv.Itoa(longest) + ")"
		default:
			return "text"
		}
	}

	switch w.driver {
	case schema.Postgres:
		return postgresType(st, increment)
	case schema.MySQL:
		return mysqlType(st, keyed || pk)
	case schema.SQLite:
		return sqliteType(st, increment && pk)
	default:
		return oracleType(st, keyed || pk)
	}
}

func sized(name string, n int) string {
	if n > 0 {
		return name + "(" + strconv.Itoa(n) + ")"
	}

	return name
}

func decimal(name string, st sqlType, def string) string {
	switch {
	case st.prec > 0 && st.scale > 0:
		return fmt.Sprintf("%s(%d,%d)", name, st.prec, st.scale)
	case st.prec > 0:
		return fmt.Sprintf("%s(%d)", name, st.prec)
	}

	return name + def
}

func postgresType(st sqlType, increment bool) string {
	switch st.typ {
	case schema.Text:
		if st.fixedChar {
			return sized("char", st.length)
		}
		if st.length > 0 {
			return sized("varchar", st.length)
		}
		return "text"
	case schema.Bool:
		return "boolean"
	case schema.Int16:
		return map[bool]string{true: "smallserial", false: "smallint"}[increment]
	case schema.Int32:
		return map[bool]string{true: "serial", false: "integer"}[increment]
	case schema.Int64:
		return map[bool]string{true: "bigserial", false: "bigint"}[increment]
	case schema.Float32:
		return "real"
	case schema.Float64:
		return "double precision"
	case schema.Decimal:
		return decimal("numeric", st, "")
	case schema.Bytes:
		return "bytea"
	case schema.Date:
		return "date"
	case schema.Time:
		return "time"
	case schema.Timestamp:
		return "timestamp"
	case schema.TimestampTZ:
		return "timestamptz"
	case schema.JSON:
		return "jsonb"
	default:
		return "uuid"
	}
}

func mysqlType(st sqlType, keyed bool) string {
	switch st.typ {
	case schema.Text:
		switch {
		case st.fixedChar:
			return sized("char", max(st.length, 1))
		case st.length > 0 && st.length <= 16383:
			return sized("varchar", st.length)
		case st.length > 0 || !keyed:
			return "text"
		}
		return "varchar(255)"
	case schema.Bool:
		return "boolean"
	case schema.Int16:
		return "smallint"
	case schema.Int32:
		return "int"
	case schema.Int64:
		return "bigint"
	case schema.Float32:
		return "float"
	case schema.Float64:
		return "double"
	case schema.Decimal:
		return decimal("decimal", st, "(65,30)")
	case schema.Bytes:
		if keyed {
			return "varbinary(255)"
		}
		return "blob"
	case schema.Date:
		return "date"
	case schema.Time:
		return "time"
	case schema.Timestamp:
		return "datetime"
	case schema.TimestampTZ:
		return "timestamp"
	case schema.JSON:
		return "json"
	default:
		return "char(36)"
	}
}

func sqliteType(st sqlType, rowid bool) string {
	switch st.typ {
	case schema.Text:
		if st.length > 0 {
			return sized(map[bool]string{true: "char", false: "varchar"}[st.fixedChar], st.length)
		}
		return "text"
	case schema.Bool:
		return "boolean"
	case schema.Int16, schema.Int32, schema.Int64:
		if rowid { // only INTEGER PRIMARY KEY is the rowid
			return "integer"
		}
		return map[schema.Type]string{schema.Int16: "smallint", schema.Int32: "integer", schema.Int64: "bigint"}[st.typ]
	case schema.Float32:
		return "real"
	case schema.Float64:
		return "double"
	case schema.Decimal:
		return decimal("decimal", st, "")
	case schema.Bytes:
		return "blob"
	case schema.Date:
		return "date"
	case schema.Time:
		return "time"
	case schema.Timestamp, schema.TimestampTZ:
		return "datetime"
	case schema.JSON:
		return "json"
	default:
		return "uuid"
	}
}

func oracleType(st sqlType, keyed bool) string {
	switch st.typ {
	case schema.Text:
		switch {
		case st.fixedChar:
			return sized("CHAR", max(min(st.length, 2000), 1))
		case st.length > 0 && st.length <= 4000:
			return sized("VARCHAR2", st.length)
		case st.length > 0 && !keyed:
			return "CLOB"
		case keyed:
			return "VARCHAR2(255)"
		}
		return "VARCHAR2(4000)"
	case schema.Bool:
		return "BOOLEAN"
	case schema.Int16:
		return "NUMBER(5)"
	case schema.Int32:
		return "NUMBER(10)"
	case schema.Int64:
		return "NUMBER(19)"
	case schema.Float32:
		return "BINARY_FLOAT"
	case schema.Float64:
		return "BINARY_DOUBLE"
	case schema.Decimal:
		return decimal("NUMBER", st, "")
	case schema.Bytes:
		if keyed {
			return "RAW(255)"
		}
		return "BLOB"
	case schema.Date:
		return "DATE"
	case schema.Time:
		return "VARCHAR2(15)"
	case schema.Timestamp:
		return "TIMESTAMP"
	case schema.TimestampTZ:
		return "TIMESTAMP WITH TIME ZONE"
	case schema.JSON:
		return "JSON"
	default:
		return "VARCHAR2(36)"
	}
}

// defaultValue writes the default of a column, or "" for none.
func (w *writer) defaultValue(c *Column, st sqlType, typ string) string {
	d := c.Default
	if d == nil {
		return ""
	}
	low := strings.ToLower(typ)
	isText := strings.Contains(low, "text") || strings.Contains(low, "blob") || strings.Contains(low, "json")
	switch d.Kind {
	case DefaultNull:
		return "NULL"
	case DefaultNow:
		if st.raw == "" && st.typ == schema.Date {
			if w.driver == schema.MySQL {
				return "(CURRENT_DATE)"
			}
			return "CURRENT_DATE"
		}
		return "CURRENT_TIMESTAMP"
	case DefaultUUID:
		switch w.driver {
		case schema.Postgres:
			return "gen_random_uuid()"
		case schema.MySQL:
			return "(uuid())"
		case schema.Oracle:
			return "LOWER(REGEXP_REPLACE(RAWTOHEX(SYS_GUID()), '(.{8})(.{4})(.{4})(.{4})(.{12})', '\\1-\\2-\\3-\\4-\\5'))"
		}
		return "" // the application makes it
	case DefaultBool:
		v := strings.EqualFold(d.Value, "true") || d.Value == "1"
		if st.raw == "" && st.enum == nil && st.typ != schema.Bool {
			return map[bool]string{true: "1", false: "0"}[v]
		}
		return map[bool]string{true: "TRUE", false: "FALSE"}[v]
	case DefaultNumber:
		if st.typ == schema.Text && st.raw == "" && st.enum == nil {
			return w.textDefault(quote(d.Value), isText)
		}
		return d.Value
	case DefaultExpr:
		switch w.driver {
		case schema.MySQL, schema.SQLite:
			if !strings.HasPrefix(d.Value, "(") && strings.ContainsAny(d.Value, "( ") {
				return "(" + d.Value + ")"
			}
		}
		return d.Value
	}
	if st.array && w.driver == schema.Postgres && !strings.HasPrefix(d.Value, "{") {
		return quote("{" + d.Value + "}")
	}

	return w.textDefault(quote(d.Value), isText)
}

// textDefault wraps a literal default of a MySQL TEXT, BLOB or JSON column in brackets.
func (w *writer) textDefault(literal string, isText bool) string {
	if w.driver == schema.MySQL && isText {
		return "(" + literal + ")"
	}

	return literal
}

// foreignKey writes the constraint of a reference.
func (w *writer) foreignKey(r *Ref) string {
	name := r.Name
	if name == "" {
		name = w.constraintName(append(append([]string{r.Table}, r.Columns...), "fkey")...)
	}
	sql := fmt.Sprintf("CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (%s)",
		w.ident(name), w.list(r.Columns), w.ident(r.RefTable), w.list(r.RefColumns))
	if a := w.action(r.OnDelete, true); a != "" {
		sql += " ON DELETE " + a
	}
	if a := w.action(r.OnUpdate, false); a != "" {
		sql += " ON UPDATE " + a
	}

	return sql
}

// action writes a referential action the database supports, or "".
func (w *writer) action(a string, onDelete bool) string {
	a = strings.ToUpper(strings.Join(strings.Fields(strings.NewReplacer("_", " ", "-", " ").Replace(a)), " "))
	switch a {
	case "CASCADE", "SET NULL", "SET DEFAULT", "RESTRICT":
	case "SETNULL":
		a = "SET NULL"
	case "SETDEFAULT":
		a = "SET DEFAULT"
	default: // NO ACTION is the default everywhere
		return ""
	}
	switch w.driver {
	case schema.Oracle:
		if !onDelete || a != "CASCADE" && a != "SET NULL" {
			return ""
		}
	case schema.MySQL:
		if a == "SET DEFAULT" { // InnoDB refuses it
			return ""
		}
	}

	return a
}

// checkNames refuses names longer than the database allows: PostgreSQL would cut them silently.
func (w *writer) checkNames() error {
	limit := nameLimits[w.driver]
	long := func(kind, name string) error {
		if len(name) > limit {
			return fmt.Errorf("%s name %s is %d bytes long: %s allows %d", kind, name, len(name), w.driver, limit)
		}
		return nil
	}
	for _, t := range w.m.Tables {
		if err := long("table", t.Name); err != nil {
			return err
		}
		for _, c := range t.Columns {
			if err := long("column", t.Name+"."+c.Name); err != nil && len(c.Name) > limit {
				return fmt.Errorf("column name %s.%s is %d bytes long: %s allows %d", t.Name, c.Name, len(c.Name), w.driver, limit)
			}
		}
		for _, ix := range t.Indexes {
			if err := long("index", ix.Name); err != nil {
				return err
			}
		}
	}
	for _, e := range w.m.Enums {
		if err := long("type", e.Name); err != nil && w.driver == schema.Postgres {
			return err
		}
	}
	for _, r := range w.m.Refs {
		if err := long("constraint", r.Name); err != nil {
			return err
		}
	}

	return nil
}
