// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dbEngine

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// Dialect adapts the SQL written by SQLBuilder to a database.
//
// SQLBuilder writes PostgreSQL-style placeholders ($1, $2, ...) and asks the
// dialect for everything else that differs between databases. A Table selects
// its dialect by implementing DialectProvider; tables without one use PostgreSQL.
type Dialect interface {
	// Name of the database family: "postgres", "mysql", "sqlite", "oracle".
	Name() string
	// Rebind converts $n placeholders of sql into the dialect's own and returns
	// the arguments in the order those placeholders need them. A placeholder used
	// twice gets its argument twice, and "=ANY($n)" with a slice becomes "IN (...)"
	// where the database has no arrays.
	Rebind(sql string, args []any) (string, []any)
	// QuoteIdent quotes an identifier that is not a plain name (e.g. has a space).
	QuoteIdent(name string) string
	// Paging returns the clause for Offset and FetchOnlyRows (0 = not set).
	Paging(offset, limit int) string
	// Regex returns a condition matching column against the regular expression pattern.
	Regex(column, pattern string, caseInsensitive bool) string
	// Concat returns a string concatenation of SQL expressions.
	Concat(parts ...string) string
	// Upsert returns an INSERT that updates the update columns when a row with the
	// same conflict columns exists, or does nothing when update is empty.
	// Values are written as $1..$n in the order of columns.
	Upsert(table string, columns, conflict, update []string) string
}

// DialectProvider is implemented by tables of databases other than PostgreSQL.
type DialectProvider interface {
	Dialect() Dialect
}

// DialectOf returns the dialect of table: its own one or PostgreSQL.
func DialectOf(table Table) Dialect {
	if p, ok := table.(DialectProvider); ok {
		if d := p.Dialect(); d != nil {
			return d
		}
	}

	return PostgreSQL
}

// PostgreSQL is the dialect SQLBuilder has always produced.
var PostgreSQL Dialect = postgresDialect{}

type postgresDialect struct{}

func (postgresDialect) Name() string { return "postgres" }

func (postgresDialect) Rebind(sql string, args []any) (string, []any) { return sql, args }

func (postgresDialect) QuoteIdent(name string) string { return `"` + name + `"` }

func (postgresDialect) Paging(offset, limit int) string {
	s := ""
	if offset > 0 {
		s += fmt.Sprintf(" offset %d ", offset)
	}
	if limit > 0 {
		s += fmt.Sprintf(" fetch first %d rows only ", limit)
	}

	return s
}

func (postgresDialect) Regex(column, pattern string, caseInsensitive bool) string {
	if caseInsensitive {
		return column + " ~* " + pattern
	}

	return column + " ~ " + pattern
}

func (postgresDialect) Concat(parts ...string) string {
	return "concat(" + strings.Join(parts, ", ") + ")"
}

func (postgresDialect) Upsert(table string, columns, conflict, update []string) string {
	s := fmt.Sprintf("INSERT INTO %s(%s) VALUES (%s) ON CONFLICT (%s) ",
		table, strings.Join(columns, ","), Placeholders(1, len(columns)), strings.Join(conflict, ","))
	if len(update) == 0 {
		return s + "DO NOTHING"
	}

	sets := make([]string, len(update))
	for i, name := range update {
		sets[i] = fmt.Sprintf("%s=EXCLUDED.%[1]s", name)
	}

	return s + "DO UPDATE SET " + strings.Join(sets, ", ")
}

// Placeholders returns "$from,...,$(from+count-1)".
func Placeholders(from, count int) string {
	s := make([]string, count)
	for i := range s {
		s[i] = "$" + strconv.Itoa(from+i)
	}

	return strings.Join(s, ",")
}

// RebindPositional rewrites the $n placeholders of sql with mark(i), where i
// counts the new placeholders from 1, and returns the arguments in the new
// order. Placeholders inside quoted strings and identifiers are left alone.
// When expandAny is set, "=ANY($n)" with a slice argument becomes
// " IN (p1, p2, ...)", or " IN (NULL)" for an empty slice.
func RebindPositional(sql string, args []any, expandAny bool, mark func(i int) string) (string, []any) {
	var (
		out     strings.Builder
		newArgs = make([]any, 0, len(args))
	)
	next := func(arg any) string {
		newArgs = append(newArgs, arg)
		return mark(len(newArgs))
	}

	for i := 0; i < len(sql); i++ {
		c := sql[i]
		switch c {
		case '\'', '"', '`':
			j := closingQuote(sql, i)
			out.WriteString(sql[i:j])
			i = j - 1
			continue

		case '=':
			if expandAny && strings.HasPrefix(sql[i:], "=ANY($") {
				n, end := readNumber(sql, i+len("=ANY($"))
				if n > 0 && end < len(sql) && sql[end] == ')' && n <= len(args) {
					if list, ok := sliceValues(args[n-1]); ok {
						out.WriteString(" IN (")
						if len(list) == 0 {
							out.WriteString("NULL")
						}
						for k, v := range list {
							if k > 0 {
								out.WriteString(", ")
							}
							out.WriteString(next(v))
						}
						out.WriteByte(')')
						i = end
						continue
					}
				}
			}

		case '$':
			if n, end := readNumber(sql, i+1); n > 0 && n <= len(args) {
				out.WriteString(next(args[n-1]))
				i = end - 1
				continue
			}
		}
		out.WriteByte(c)
	}

	return out.String(), newArgs
}

// closingQuote returns the index after the quoted part that starts at sql[start].
func closingQuote(sql string, start int) int {
	q := sql[start]
	for i := start + 1; i < len(sql); i++ {
		if sql[i] == q {
			if i+1 < len(sql) && sql[i+1] == q { // doubled quote is an escaped one
				i++
				continue
			}
			return i + 1
		}
	}

	return len(sql)
}

func readNumber(s string, from int) (n, end int) {
	end = from
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == from {
		return 0, from
	}
	n, _ = strconv.Atoi(s[from:end])

	return n, end
}

func sliceValues(v any) ([]any, bool) {
	if v == nil {
		return nil, false
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice || rv.Type().Elem().Kind() == reflect.Uint8 { // []byte is a value
		return nil, false
	}

	list := make([]any, rv.Len())
	for i := range list {
		list[i] = rv.Index(i).Interface()
	}

	return list, true
}
