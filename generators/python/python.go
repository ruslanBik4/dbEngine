// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package python generates Python data access code from a database schema:
// a package with one module per table, holding a dataclass for the rows and a
// repository with plain SQL over a DB-API 2.0 connection (PEP 249).
//
// The code needs Python 3.10+ and the driver of the database, which also sets
// the parameter style of the SQL: psycopg 3 for PostgreSQL, PyMySQL (or
// mysqlclient) for MySQL and MariaDB, the standard sqlite3 module for SQLite
// and python-oracledb for Oracle. Repositories do not commit: call
// connection.commit() as your transactions need.
package python

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"unicode/utf8"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// Options of the generator.
type Options struct {
	Dst string // output directory: the Python package
}

// Drivers maps the database families to the DB-API module the code is written for.
var Drivers = map[string]string{
	schema.Postgres: "psycopg",
	schema.MySQL:    "pymysql",
	schema.SQLite:   "sqlite3",
	schema.Oracle:   "oracledb",
}

// Generate writes __init__.py, _dbengine.py and <table>.py for every table of s.
func Generate(s *schema.Schema, opt Options) error {
	if _, ok := Drivers[s.Driver]; !ok {
		return fmt.Errorf("python: unknown database %q", s.Driver)
	}
	if err := os.MkdirAll(opt.Dst, 0o755); err != nil {
		return err
	}

	var exports, names []string
	modules := map[string]bool{"_dbengine": true, "__init__": true}
	for _, t := range s.Tables {
		data := newTable(s, t)
		for modules[data.Module] {
			data.Module += "_"
		}
		modules[data.Module] = true

		var buf bytes.Buffer
		if err := tableTpl.Execute(&buf, data); err != nil {
			return fmt.Errorf("%s: %w", t.Name, err)
		}
		if err := os.WriteFile(filepath.Join(opt.Dst, data.Module+".py"), buf.Bytes(), 0o644); err != nil {
			return err
		}
		exports = append(exports, fmt.Sprintf("from .%s import %s, %sRepository", data.Module, data.Class, data.Class))
		names = append(names, data.Class, data.Class+"Repository")
	}
	sort.Strings(exports)
	sort.Strings(names)

	var buf bytes.Buffer
	err := initTpl.Execute(&buf, map[string]any{"Driver": s.Driver, "Module": Drivers[s.Driver], "Imports": exports, "Names": names})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(opt.Dst, "__init__.py"), buf.Bytes(), 0o644); err != nil {
		return err
	}

	buf.Reset()
	if err := supportTpl.Execute(&buf, map[string]any{"Driver": s.Driver, "Style": paramStyles[s.Driver]}); err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(opt.Dst, "_dbengine.py"), buf.Bytes(), 0o644)
}

// paramStyles of the drivers (PEP 249 paramstyle).
var paramStyles = map[string]string{
	schema.Postgres: "pyformat",
	schema.MySQL:    "pyformat",
	schema.SQLite:   "named",
	schema.Oracle:   "named",
}

var keywords = map[string]bool{}

func init() {
	for _, k := range strings.Fields(`False None True and as assert async await break class continue def del elif else
		except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield
		match case type self`) {
		keywords[k] = true
	}
}

type column struct {
	schema.Column
	Field string // dataclass field
	Type  string // annotation
	Read  string // converter of a fetched value
	Write string // converter of a parameter, "" for none
	Param string // parameter name in the SQL
}

type statement struct {
	SQL  string
	Args []column
}

type table struct {
	schema.Table
	Driver, Module, Class string
	Imports               []string // modules the annotations need
	Columns               []column
	Primary               []column
	AutoIncrement         *column
	Select                string
	Find                  statement
	Insert                statement
	Update                statement
	Upsert                statement
	Delete                statement
}

func newTable(s *schema.Schema, t schema.Table) table {
	res := table{Table: t, Driver: s.Driver, Module: schema.Safe(schema.Snake(t.Name), keywords, "_"),
		Class: schema.Pascal(t.Name)}
	if strings.HasSuffix(res.Class, "Repository") {
		res.Class += "Row"
	}

	byName := map[string]column{}
	for _, c := range t.Columns {
		col := column{Column: c, Field: schema.Safe(schema.Snake(c.Name), keywords, "_"), Param: "p_" + schema.Snake(c.Name)}
		col.Type, col.Read, col.Write = pyType(s.Driver, c)
		if c.Nullable || c.AutoIncrement {
			col.Type += " | None"
		}
		res.Columns = append(res.Columns, col)
		byName[c.Name] = col
		if c.Primary {
			res.Primary = append(res.Primary, col)
		}
	}
	for i := range res.Columns {
		if res.Columns[i].AutoIncrement && res.Columns[i].Primary {
			res.AutoIncrement = &res.Columns[i]
		}
	}
	for _, m := range []string{"datetime", "decimal", "uuid"} {
		for _, c := range res.Columns {
			if strings.Contains(c.Type, m+".") {
				res.Imports = append(res.Imports, m)
				break
			}
		}
	}

	place := func(c schema.Column, _ int) string {
		p := "\x00" + byName[c.Name].Param + "\x00"
		if s.Driver == schema.Postgres && c.Type == schema.JSON && c.Cast == "" {
			p = "CAST(" + p + " AS " + c.DBType + ")" // the parameter is JSON text
		}
		return p
	}
	conv := func(st schema.Statement) statement {
		res := statement{SQL: params(s.Driver, st.SQL)}
		seen := map[string]bool{}
		for _, c := range st.Args {
			if !seen[c.Name] {
				seen[c.Name] = true
				res.Args = append(res.Args, byName[c.Name])
			}
		}
		return res
	}

	st := s.SQL(t, place)
	res.Select = params(s.Driver, st.Select)
	res.Find, res.Update, res.Upsert, res.Delete = conv(st.Find), conv(st.Update), conv(st.Upsert), conv(st.Delete)
	res.Insert = conv(st.Insert)
	if res.AutoIncrement != nil && res.Insert.SQL != "" {
		id := s.Ident(res.AutoIncrement.Name)
		switch s.Driver {
		case schema.Postgres, schema.SQLite:
			res.Insert.SQL += " RETURNING " + id
		case schema.Oracle:
			res.Insert.SQL += " RETURNING " + id + " INTO :new_id"
		}
	}

	return res
}

// params writes the placeholders of the driver: %(name)s escaping other % for
// pyformat, :name for named.
func params(driver, sql string) string {
	if paramStyles[driver] == "pyformat" {
		sql = strings.ReplaceAll(sql, "%", "%%")
	}
	parts := strings.Split(sql, "\x00")
	var b strings.Builder
	for i, p := range parts {
		switch {
		case i%2 == 0:
			b.WriteString(p)
		case paramStyles[driver] == "pyformat":
			b.WriteString("%(" + p + ")s")
		default:
			b.WriteString(":" + p)
		}
	}

	return b.String()
}

// pyType returns the annotation of a column and the converters of fetched values and parameters.
func pyType(driver string, c schema.Column) (typ, read, write string) {
	switch c.Type {
	case schema.Bool:
		typ, read = "bool", "to_bool"
		if driver == schema.SQLite {
			write = "int_param"
		}
	case schema.Int16, schema.Int32, schema.Int64:
		typ, read = "int", "to_int"
	case schema.Float32, schema.Float64:
		typ, read = "float", "to_float"
	case schema.Decimal:
		typ, read = "decimal.Decimal", "to_decimal"
	case schema.Bytes:
		typ, read = "bytes", "to_bytes"
	case schema.Date:
		typ, read = "datetime.date", "to_date"
	case schema.Time:
		typ, read = "datetime.time", "to_time"
	case schema.Timestamp, schema.TimestampTZ:
		typ, read = "datetime.datetime", "to_datetime"
	case schema.JSON:
		typ, read, write = "Any", "to_json", "json_param"
	case schema.UUID:
		typ, read = "uuid.UUID", "to_uuid"
		if driver != schema.Postgres {
			write = "str_param"
		}
	default: // text, casts
		typ, read = "str", "to_str"
	}
	if c.Cast != "" && c.Type != schema.JSON {
		typ, read, write = "str", "to_str", ""
	}

	if driver == schema.SQLite {
		switch c.Type {
		case schema.Date, schema.Time, schema.Timestamp, schema.TimestampTZ:
			write = "iso_param"
		case schema.Decimal:
			write = "str_param"
		}
	}

	if c.Array && c.Cast == "" {
		typ, read = "list["+typ+"]", "array("+read+")"
		if write != "" {
			write = "array_param(" + write + ")"
		}
	}

	return typ, read, write
}

// pyString writes a Python string literal; a long one is split at spaces into
// adjacent literals in brackets, so lines stay short.
func pyString(s string) string {
	const width = 76
	if len(s) <= width {
		return strconv.Quote(s)
	}

	var parts []string
	for len(s) > width {
		cut := strings.LastIndexByte(s[:width], ' ')
		if cut <= 0 {
			cut = width
			for cut < len(s) && !utf8.RuneStart(s[cut]) {
				cut++
			}
		}
		parts = append(parts, s[:cut])
		s = s[cut:]
	}
	parts = append(parts, s)

	var b strings.Builder
	b.WriteString("(\n")
	for _, p := range parts {
		b.WriteString("        " + strconv.Quote(p) + "\n")
	}
	b.WriteString("    )")

	return b.String()
}

// docString cleans text for a docstring.
func docString(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"""`, `\"\"\"`, "\n", " ").Replace(s)
}

var funcs = template.FuncMap{
	"str": pyString, "doc": docString,
	"args": func(cols []column) string {
		list := make([]string, len(cols))
		for i, c := range cols {
			list[i] = c.Field + ": " + strings.TrimSuffix(c.Type, " | None")
		}
		return strings.Join(list, ", ")
	},
	"value": func(c column, src string) string {
		if c.Write == "" {
			return src
		}
		if strings.HasPrefix(c.Write, "array_param(") {
			return "_db." + strings.Replace(c.Write, "(", "(_db.", 1) + "(" + src + ")"
		}
		return "_db." + c.Write + "(" + src + ")"
	},
	"read": func(c column) string {
		if strings.HasPrefix(c.Read, "array(") {
			return "_db." + strings.Replace(c.Read, "(", "(_db.", 1)
		}
		return "_db." + c.Read
	},
}

var tableTpl = template.Must(template.New("table").Funcs(funcs).Parse(`# Generated by dbEngine generate_db -lang python from {{.Driver}} {{if .View}}view{{else}}table{{end}} '{{.Name}}'. Do not edit.
"""Rows of {{if .View}}view{{else}}table{{end}} {{.Name}}{{with .Comment}}: {{doc .}}{{end}}."""

from __future__ import annotations

import contextlib
import dataclasses
{{- range .Imports}}
import {{.}}
{{- end}}
from typing import Any

from . import _dbengine as _db

__all__ = ["{{.Class}}", "{{.Class}}Repository"]


@dataclasses.dataclass(kw_only=True)
class {{.Class}}:
    """Row of {{if .View}}view{{else}}table{{end}} {{.Name}}.{{with .Comment}} {{doc .}}{{end}}"""
{{range .Columns}}
    {{.Field}}: {{.Type}}{{if or .Nullable .AutoIncrement}} = None{{end}}
    """{{.DBType}}{{if .Primary}}, primary key{{end}}{{if .AutoIncrement}}, auto increment{{end}}{{if .Nullable}}, nullable{{end}}{{with .Comment}}: {{doc .}}{{end}}"""
{{- end}}


def _row(r: Any) -> {{.Class}}:
    return {{.Class}}(
{{- range $i, $c := .Columns}}
        {{$c.Field}}={{read $c}}(r[{{$i}}]),
{{- end}}
    )
{{- define "params"}}{
{{- range .}}
            "{{.Param}}": {{value . (printf "row.%s" .Field)}},
{{- end}}
        }{{end}}
{{- define "keyparams"}}{
{{- range .}}
            "{{.Param}}": {{value . .Field}},
{{- end}}
        }{{end}}


class {{.Class}}Repository:
    """Data access for {{if .View}}view{{else}}table{{end}} {{.Name}} over a DB-API connection ({{.Driver}}).

    The methods do not commit: call conn.commit() when your transaction is done.
    """

    SELECT_SQL = {{str .Select}}
    """SELECT of all columns, to extend with WHERE, ORDER BY ..."""
{{- with .Find.SQL}}
    FIND_SQL = {{str .}}
{{- end}}
{{- with .Insert.SQL}}
    INSERT_SQL = {{str .}}
{{- end}}
{{- with .Update.SQL}}
    UPDATE_SQL = {{str .}}
{{- end}}
{{- with .Upsert.SQL}}
    UPSERT_SQL = {{str .}}
{{- end}}
{{- with .Delete.SQL}}
    DELETE_SQL = {{str .}}
{{- end}}

    def __init__(self, conn: Any) -> None:
        self.conn = conn

    def select_all(self) -> list[{{.Class}}]:
        """Returns all rows."""
        return self.select()

    def select(self, where: str = "", params: Any = None) -> list[{{.Class}}]:
        """Returns the rows matching where: SQL after WHERE with {{if eq .Driver "postgres" "mysql"}}%(name)s{{else}}:name{{end}} parameters."""
        sql = self.SELECT_SQL + (" WHERE " + where if where else "")
        with contextlib.closing(self.conn.cursor()) as cur:
            cur.execute(sql, params if params is not None else _db.NO_PARAMS)
            return [_row(r) for r in cur.fetchall()]
{{- if .Find.SQL}}

    def find(self, {{args .Primary}}) -> {{.Class}} | None:
        """Returns the row with the primary key, or None."""
        params = {{template "keyparams" .Primary}}
        with contextlib.closing(self.conn.cursor()) as cur:
            cur.execute(self.FIND_SQL, params)
            r = cur.fetchone()
            return _row(r) if r is not None else None
{{- end}}
{{- if .Insert.SQL}}
{{- if .AutoIncrement}}

    def insert(self, row: {{.Class}}) -> int:
        """Inserts row and returns the new {{.AutoIncrement.Name}}; row.{{.AutoIncrement.Field}} is set too."""
        params: dict[str, Any] = {{template "params" .Insert.Args}}
        with contextlib.closing(self.conn.cursor()) as cur:
{{- if eq .Driver "oracle"}}
            new_id = cur.var(int)
            params["new_id"] = new_id
            cur.execute(self.INSERT_SQL, params)
            value = new_id.getvalue()
            key = int(value[0] if isinstance(value, list) else value)
{{- else if eq .Driver "mysql"}}
            cur.execute(self.INSERT_SQL, params)
            key = int(cur.lastrowid)
{{- else}}
            cur.execute(self.INSERT_SQL, params)
            key = int(cur.fetchone()[0])
{{- end}}
        row.{{.AutoIncrement.Field}} = key
        return key
{{- else}}

    def insert(self, row: {{.Class}}) -> int:
        """Inserts row and returns the number of inserted rows."""
        params = {{template "params" .Insert.Args}}
        with contextlib.closing(self.conn.cursor()) as cur:
            cur.execute(self.INSERT_SQL, params)
            return int(cur.rowcount)
{{- end}}
{{- end}}
{{- if .Update.SQL}}

    def update(self, row: {{.Class}}) -> int:
        """Saves row by its primary key and returns the number of changed rows."""
        params = {{template "params" .Update.Args}}
        with contextlib.closing(self.conn.cursor()) as cur:
            cur.execute(self.UPDATE_SQL, params)
            return int(cur.rowcount)
{{- end}}
{{- if .Upsert.SQL}}

    def upsert(self, row: {{.Class}}) -> int:
        """Inserts row, or updates the row with the same {{range $i, $c := .Conflict}}{{if $i}}, {{end}}{{$c.Name}}{{end}}; returns the driver's row count."""
        params = {{template "params" .Upsert.Args}}
        with contextlib.closing(self.conn.cursor()) as cur:
            cur.execute(self.UPSERT_SQL, params)
            return int(cur.rowcount)
{{- end}}
{{- if .Delete.SQL}}

    def delete(self, {{args .Primary}}) -> int:
        """Deletes the row with the primary key and returns the number of deleted rows."""
        params = {{template "keyparams" .Primary}}
        with contextlib.closing(self.conn.cursor()) as cur:
            cur.execute(self.DELETE_SQL, params)
            return int(cur.rowcount)
{{- end}}
`))

var initTpl = template.Must(template.New("init").Parse(`# Generated by dbEngine generate_db -lang python from a {{.Driver}} database. Do not edit.
"""Data access for the tables of a {{.Driver}} database over a DB-API connection ({{.Module}}).

Every table has a dataclass for its rows and a repository::

    repo = UsersRepository(conn)
    user = repo.find(id=1)

Repositories do not commit: call conn.commit() when your transaction is done.
"""

{{range .Imports}}{{.}}
{{end}}
__all__ = [
{{- range .Names}}
    "{{.}}",
{{- end}}
]
`))

var supportTpl = template.Must(template.New("support").Parse(`# Generated by dbEngine generate_db -lang python. Do not edit.
"""Value conversions of the generated repositories ({{.Driver}})."""

from __future__ import annotations

import datetime
import decimal
import json
import uuid
from collections.abc import Callable
from typing import Any

PARAMSTYLE = "{{.Style}}"
"""Parameter style of the SQL (PEP 249): {{if eq .Style "pyformat"}}%(name)s{{else}}:name{{end}}."""

NO_PARAMS: Any = {{if eq .Style "pyformat"}}(){{else}}{}{{end}}
"""Parameters of a statement without parameters{{if eq .Style "pyformat"}}: turns %% back into %{{end}}."""


# The converters return Any: the dataclass fields are typed, and a NULL in a
# NOT NULL column cannot be fetched.


def _text(v: Any) -> Any:
    return v.read() if hasattr(v, "read") else v  # Oracle LOB


def to_str(v: Any) -> Any:
    if v is None:
        return None
    v = _text(v)
    return v.decode() if isinstance(v, (bytes, bytearray)) else str(v)


def to_bool(v: Any) -> Any:
    if v is None:
        return None
    if isinstance(v, str):
        return v.strip().lower() in ("1", "t", "true", "y", "yes")
    return bool(v)


def to_int(v: Any) -> Any:
    return None if v is None else int(v)


def to_float(v: Any) -> Any:
    return None if v is None else float(v)


def to_decimal(v: Any) -> Any:
    if v is None or isinstance(v, decimal.Decimal):
        return v
    return decimal.Decimal(str(v))


def to_bytes(v: Any) -> Any:
    if v is None:
        return None
    v = _text(v)
    return v.encode() if isinstance(v, str) else bytes(v)


def to_date(v: Any) -> Any:
    if v is None:
        return None
    if isinstance(v, datetime.datetime):
        return v.date()
    if isinstance(v, datetime.date):
        return v
    return datetime.date.fromisoformat(str(v)[:10])


def to_time(v: Any) -> Any:
    if v is None or isinstance(v, datetime.time):
        return v
    if isinstance(v, datetime.timedelta):  # MySQL TIME
        seconds = int(v.total_seconds())
        return datetime.time(seconds // 3600 % 24, seconds // 60 % 60, seconds % 60, v.microseconds)
    if isinstance(v, datetime.datetime):
        return v.timetz()
    return datetime.time.fromisoformat(str(v))


def to_datetime(v: Any) -> Any:
    if v is None or isinstance(v, datetime.datetime):
        return v
    if isinstance(v, datetime.date):
        # a DATE has no zone: midnight, naive
        return datetime.datetime.combine(v, datetime.time.min)
    return datetime.datetime.fromisoformat(str(v))


def to_json(v: Any) -> Any:
    if v is None:
        return None
    v = _text(v)
    return json.loads(v) if isinstance(v, (str, bytes, bytearray)) else v


def to_uuid(v: Any) -> Any:
    if v is None or isinstance(v, uuid.UUID):
        return v
    if isinstance(v, (bytes, bytearray)) and len(v) == 16:
        return uuid.UUID(bytes=bytes(v))
    return uuid.UUID(str(v))


def array(conv: Callable[[Any], Any]) -> Callable[[Any], Any]:
    return lambda v: None if v is None else [conv(x) for x in v]


def json_param(v: Any) -> Any:
    """JSON columns hold Python values (dict, list, str, ...): they are sent encoded."""
    return None if v is None else json.dumps(v)


def str_param(v: Any) -> Any:
    return None if v is None else str(v)


def int_param(v: Any) -> Any:
    return None if v is None else int(v)


def iso_param(v: Any) -> Any:
    if v is None:
        return None
    return v.isoformat(sep=" ") if isinstance(v, datetime.datetime) else v.isoformat()


def array_param(conv: Callable[[Any], Any]) -> Callable[[Any], Any]:
    return lambda v: None if v is None else [conv(x) for x in v]
`))
