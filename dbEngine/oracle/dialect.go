// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package oracle

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

// Dialect writes SQL for Oracle Database 12c or newer.
var Dialect dbEngine.Dialect = dialect{}

type dialect struct{}

func (dialect) Name() string { return "oracle" }

func (dialect) Rebind(sql string, args []any) (string, []any) {
	return dbEngine.RebindPositional(sql, args, true, func(i int) string { return ":" + strconv.Itoa(i) })
}

func (dialect) QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (dialect) Paging(offset, limit int) string {
	s := ""
	if offset > 0 {
		s += fmt.Sprintf(" OFFSET %d ROWS", offset)
	}
	if limit > 0 {
		s += fmt.Sprintf(" FETCH NEXT %d ROWS ONLY", limit)
	}

	return s
}

func (dialect) Regex(column, pattern string, caseInsensitive bool) string {
	if caseInsensitive {
		return "REGEXP_LIKE(" + column + ", " + pattern + ", 'i')"
	}

	return "REGEXP_LIKE(" + column + ", " + pattern + ")"
}

func (dialect) Concat(parts ...string) string {
	return "(" + strings.Join(parts, " || ") + ")"
}

// Upsert writes a MERGE that matches rows on the conflict columns.
func (dialect) Upsert(table string, columns, conflict, update []string) string {
	source := make([]string, len(columns))
	values := make([]string, len(columns))
	for i, name := range columns {
		source[i] = fmt.Sprintf("$%d AS %s", i+1, name)
		values[i] = "s." + name
	}

	on := make([]string, 0, len(conflict))
	for _, target := range conflict {
		for name := range strings.SplitSeq(target, ",") {
			name = strings.TrimSpace(name)
			on = append(on, fmt.Sprintf("t.%s = s.%[1]s", name))
		}
	}

	s := fmt.Sprintf("MERGE INTO %s t USING (SELECT %s FROM dual) s ON (%s)",
		table, strings.Join(source, ", "), strings.Join(on, " AND "))
	if len(update) > 0 {
		sets := make([]string, len(update))
		for i, name := range update {
			sets[i] = fmt.Sprintf("t.%s = s.%[1]s", name)
		}
		s += " WHEN MATCHED THEN UPDATE SET " + strings.Join(sets, ", ")
	}

	return s + fmt.Sprintf(" WHEN NOT MATCHED THEN INSERT (%s) VALUES (%s)",
		strings.Join(columns, ", "), strings.Join(values, ", "))
}
