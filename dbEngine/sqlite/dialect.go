// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sqlite

import (
	"fmt"
	"strings"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

// Dialect writes SQL for SQLite (3.35 or newer).
var Dialect dbEngine.Dialect = dialect{}

type dialect struct{}

func (dialect) Name() string { return "sqlite" }

func (dialect) Rebind(sql string, args []any) (string, []any) {
	return dbEngine.RebindPositional(sql, args, true, func(int) string { return "?" })
}

func (dialect) QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (dialect) Paging(offset, limit int) string {
	switch {
	case limit > 0 && offset > 0:
		return fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset)
	case limit > 0:
		return fmt.Sprintf(" LIMIT %d", limit)
	case offset > 0:
		return fmt.Sprintf(" LIMIT -1 OFFSET %d", offset)
	default:
		return ""
	}
}

// Regex uses the REGEXP function registered by NewConn.
func (dialect) Regex(column, pattern string, caseInsensitive bool) string {
	if caseInsensitive {
		return column + " REGEXP ('(?i)' || " + pattern + ")"
	}

	return column + " REGEXP " + pattern
}

func (dialect) Concat(parts ...string) string {
	return "(" + strings.Join(parts, " || ") + ")"
}

// Upsert uses INSERT ... ON CONFLICT, as PostgreSQL does.
func (dialect) Upsert(table string, columns, conflict, update []string) string {
	s := fmt.Sprintf("INSERT INTO %s(%s) VALUES (%s) ON CONFLICT", table, strings.Join(columns, ","),
		dbEngine.Placeholders(1, len(columns)))
	if len(conflict) > 0 {
		s += " (" + strings.Join(conflict, ",") + ")"
	}
	if len(update) == 0 {
		return s + " DO NOTHING"
	}

	sets := make([]string, len(update))
	for i, name := range update {
		sets[i] = fmt.Sprintf("%s=excluded.%[1]s", name)
	}

	return s + " DO UPDATE SET " + strings.Join(sets, ", ")
}
