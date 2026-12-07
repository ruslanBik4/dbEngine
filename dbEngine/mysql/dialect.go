// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mysql

import (
	"fmt"
	"strings"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

// Dialect writes SQL for MySQL and MariaDB.
var Dialect dbEngine.Dialect = dialect{}

type dialect struct{}

func (dialect) Name() string { return "mysql" }

func (dialect) Rebind(sql string, args []any) (string, []any) {
	return dbEngine.RebindPositional(sql, args, true, func(int) string { return "?" })
}

func (dialect) QuoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func (dialect) Paging(offset, limit int) string {
	switch {
	case limit > 0 && offset > 0:
		return fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset)
	case limit > 0:
		return fmt.Sprintf(" LIMIT %d", limit)
	case offset > 0:
		// MySQL has no OFFSET without LIMIT
		return fmt.Sprintf(" LIMIT 18446744073709551615 OFFSET %d", offset)
	default:
		return ""
	}
}

func (dialect) Regex(column, pattern string, caseInsensitive bool) string {
	if caseInsensitive {
		return column + " COLLATE utf8mb4_general_ci REGEXP " + pattern
	}

	return column + " COLLATE utf8mb4_bin REGEXP " + pattern
}

func (dialect) Concat(parts ...string) string {
	return "CONCAT(" + strings.Join(parts, ", ") + ")"
}

// Upsert uses ON DUPLICATE KEY UPDATE; MySQL finds the conflicting unique key itself.
func (dialect) Upsert(table string, columns, conflict, update []string) string {
	s := fmt.Sprintf("INSERT INTO %s(%s) VALUES (%s) ON DUPLICATE KEY UPDATE ",
		table, strings.Join(columns, ","), dbEngine.Placeholders(1, len(columns)))
	if len(update) == 0 {
		// do nothing: assign a key column to itself
		first := columns[0]
		if len(conflict) > 0 {
			first = strings.Split(conflict[0], ",")[0]
		}
		return s + fmt.Sprintf("%s=%[1]s", first)
	}

	sets := make([]string, len(update))
	for i, name := range update {
		sets[i] = fmt.Sprintf("%s=VALUES(%[1]s)", name)
	}

	return s + strings.Join(sets, ", ")
}
