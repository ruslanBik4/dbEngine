// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package schema

import (
	"regexp"
	"strings"
)

// Placeholder writes the parameter for column c at position pos (from 1) of a statement:
// "$1", "?", "@Name", ":name" ...
type Placeholder func(c Column, pos int) string

// Statement is SQL with the columns of its parameters in bind order.
type Statement struct {
	SQL  string
	Args []Column
}

// Statements of one table for a database and placeholder style.
// Statements that do not apply to the table are empty.
type Statements struct {
	Select string    // all columns, no WHERE
	Find   Statement // by primary key
	Insert Statement // without the auto increment column, no RETURNING
	Update Statement // non-key columns by primary key
	Upsert Statement // insert or update on Conflict columns
	Delete Statement // by primary key
}

// ReadAs returns the expression a SELECT reads column c with, or "" for the column itself.
type ReadAs func(c Column) string

// SQL writes the statements of t. read, if given, overrides how SELECT lists read columns.
func (s *Schema) SQL(t Table, p Placeholder, read ...ReadAs) Statements {
	w := writer{driver: s.Driver, p: p}
	if len(read) > 0 {
		w.read = read[0]
	}
	st := Statements{Select: "SELECT " + w.selectList(t) + " FROM " + w.ident(t.Name)}
	if t.View {
		return st
	}

	if len(t.Primary) > 0 {
		st.Find = w.stmt(st.Select + " WHERE " + w.where(t.Primary))
		w.reset()
	}

	st.Insert = w.insert(t, t.Writable())
	w.reset()

	if t.CanUpdate() {
		set := w.assign(t.NonKey(), ", ")
		st.Update = w.stmt("UPDATE " + w.ident(t.Name) + " SET " + set + " WHERE " + w.where(t.Primary))
		w.reset()
	}

	if t.CanUpsert() {
		st.Upsert = w.upsert(t)
		w.reset()
	}

	if len(t.Primary) > 0 {
		st.Delete = w.stmt("DELETE FROM " + w.ident(t.Name) + " WHERE " + w.where(t.Primary))
	}

	return st
}

type writer struct {
	driver string
	p      Placeholder
	read   ReadAs
	args   []Column
}

func (w *writer) reset() { w.args = nil }

func (w *writer) stmt(sql string) Statement {
	return Statement{SQL: sql, Args: w.args}
}

// value writes the next placeholder for c, with a cast for PostgreSQL types without a mapping.
func (w *writer) value(c Column) string {
	w.args = append(w.args, c)
	v := w.p(c, len(w.args))
	if c.Cast != "" {
		v = "CAST(" + v + " AS " + c.Cast + ")"
	}

	return v
}

func (w *writer) selectList(t Table) string {
	list := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		list[i] = w.ident(c.Name)
		if w.read != nil {
			if expr := w.read(c); expr != "" {
				list[i] = expr + " AS " + w.ident(c.Name)
				continue
			}
		}
		if c.Cast != "" {
			list[i] = "CAST(" + list[i] + " AS text) AS " + w.ident(c.Name)
		}
	}

	return strings.Join(list, ", ")
}

func (w *writer) where(cols []Column) string {
	return w.assign(cols, " AND ")
}

func (w *writer) assign(cols []Column, sep string) string {
	list := make([]string, len(cols))
	for i, c := range cols {
		list[i] = w.ident(c.Name) + " = " + w.value(c)
	}

	return strings.Join(list, sep)
}

func (w *writer) names(cols []Column) string {
	list := make([]string, len(cols))
	for i, c := range cols {
		list[i] = w.ident(c.Name)
	}

	return strings.Join(list, ", ")
}

func (w *writer) values(cols []Column) string {
	list := make([]string, len(cols))
	for i, c := range cols {
		list[i] = w.value(c)
	}

	return strings.Join(list, ", ")
}

func (w *writer) insert(t Table, cols []Column) Statement {
	if len(cols) == 0 { // only an auto increment column
		if w.driver == MySQL {
			return w.stmt("INSERT INTO " + w.ident(t.Name) + " () VALUES ()")
		}
		return w.stmt("INSERT INTO " + w.ident(t.Name) + " DEFAULT VALUES")
	}

	return w.stmt("INSERT INTO " + w.ident(t.Name) + " (" + w.names(cols) + ") VALUES (" + w.values(cols) + ")")
}

func (w *writer) upsert(t Table) Statement {
	cols := t.Writable()
	update := make([]Column, 0, len(cols))
	for _, c := range cols {
		if !contains(t.Conflict, c.Name) {
			update = append(update, c)
		}
	}

	switch w.driver {
	case MySQL:
		ins := w.insert(t, cols)
		sets := make([]string, len(update))
		for i, c := range update {
			sets[i] = w.ident(c.Name) + " = VALUES(" + w.ident(c.Name) + ")"
		}
		if len(sets) == 0 {
			first := w.ident(t.Conflict[0].Name)
			sets = []string{first + " = " + first}
		}
		ins.SQL += " ON DUPLICATE KEY UPDATE " + strings.Join(sets, ", ")
		return ins

	case Oracle:
		src := make([]string, len(cols))
		for i, c := range cols {
			src[i] = w.value(c) + " AS " + w.ident(c.Name)
		}
		on := make([]string, len(t.Conflict))
		for i, c := range t.Conflict {
			on[i] = "t." + w.ident(c.Name) + " = s." + w.ident(c.Name)
		}
		sql := "MERGE INTO " + w.ident(t.Name) + " t USING (SELECT " + strings.Join(src, ", ") +
			" FROM dual) s ON (" + strings.Join(on, " AND ") + ")"
		if len(update) > 0 {
			sets := make([]string, len(update))
			for i, c := range update {
				sets[i] = "t." + w.ident(c.Name) + " = s." + w.ident(c.Name)
			}
			sql += " WHEN MATCHED THEN UPDATE SET " + strings.Join(sets, ", ")
		}
		vals := make([]string, len(cols))
		for i, c := range cols {
			vals[i] = "s." + w.ident(c.Name)
		}
		sql += " WHEN NOT MATCHED THEN INSERT (" + w.names(cols) + ") VALUES (" + strings.Join(vals, ", ") + ")"
		return w.stmt(sql)

	default: // PostgreSQL, SQLite
		ins := w.insert(t, cols)
		ins.SQL += " ON CONFLICT (" + w.names(t.Conflict) + ")"
		if len(update) == 0 {
			ins.SQL += " DO NOTHING"
			return ins
		}
		sets := make([]string, len(update))
		for i, c := range update {
			sets[i] = w.ident(c.Name) + " = EXCLUDED." + w.ident(c.Name)
		}
		ins.SQL += " DO UPDATE SET " + strings.Join(sets, ", ")
		return ins
	}
}

func contains(cols []Column, name string) bool {
	for _, c := range cols {
		if c.Name == name {
			return true
		}
	}

	return false
}

var regPlainIdent = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// reserved words that need quoting as identifiers in at least one database
var reserved = map[string]bool{
	"all": true, "and": true, "as": true, "asc": true, "between": true, "by": true, "case": true, "check": true,
	"column": true, "comment": true, "constraint": true, "create": true, "date": true, "default": true,
	"delete": true, "desc": true, "distinct": true, "drop": true, "else": true, "end": true, "from": true,
	"group": true, "having": true, "in": true, "index": true, "insert": true, "into": true, "is": true,
	"key": true, "level": true, "like": true, "limit": true, "mode": true, "not": true, "null": true,
	"number": true, "offset": true, "on": true, "or": true, "order": true, "primary": true, "range": true,
	"references": true, "rows": true, "select": true, "session": true, "set": true, "size": true,
	"table": true, "then": true, "to": true, "uid": true, "union": true, "unique": true, "update": true,
	"user": true, "values": true, "when": true, "where": true, "with": true,
}

// Ident quotes name when the database needs it.
func (s *Schema) Ident(name string) string {
	return ident(s.Driver, name)
}

func (w *writer) ident(name string) string { return ident(w.driver, name) }

func ident(driver, name string) string {
	if regPlainIdent.MatchString(name) && !reserved[name] {
		return name
	}

	switch driver {
	case MySQL:
		return "`" + strings.ReplaceAll(name, "`", "``") + "`"
	case Oracle:
		// dbEngine shows Oracle's upper-case names in lower case
		if name == strings.ToLower(name) {
			name = strings.ToUpper(name)
		}
		fallthrough
	default:
		return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	}
}
