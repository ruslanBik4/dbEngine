// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dbEngine

import "strings"

// CreateTableDDL is a CREATE TABLE statement split into its parts by
// ParseCreateTable. Nothing is checked against a database.
type CreateTableDDL struct {
	// Name of the table without schema and quotes; lower case unless it was quoted.
	Name string
	// Declared is the table name as written (without quotes), case kept.
	Declared string
	// Columns in declaration order.
	Columns []ColumnDDL
	// Constraints are the table-level elements: PRIMARY KEY (...), UNIQUE (...),
	// CONSTRAINT name ..., CHECK (...), FOREIGN KEY ..., LIKE ...
	Constraints []string
	// Tail is the text after the closing bracket (PARTITION BY, ENGINE=..., WITH ...).
	Tail string
}

// ColumnDDL is a column definition of CREATE TABLE.
type ColumnDDL struct {
	// Name as written, quoted names keep their quotes.
	Name string
	// Define is the rest of the definition: type, DEFAULT, NOT NULL, ...
	Define string
}

// ParseCreateTable splits a CREATE TABLE statement into name, columns and
// table constraints. It reports false when ddl is not a CREATE TABLE statement.
// Brackets, 'strings', "identifiers", $$bodies$$ and comments are handled.
func ParseCreateTable(ddl string) (*CreateTableDDL, bool) {
	head := regCreateTableHead.FindStringSubmatchIndex(ddl)
	def, ok := parseCreateTable(ddl)
	if !ok || head == nil {
		return nil, false
	}

	res := &CreateTableDDL{
		Name:        def.Name,
		Declared:    strings.Trim(ddl[head[2]:head[3]], `"`),
		Constraints: def.Constraints,
		Tail:        def.Tail,
		Columns:     make([]ColumnDDL, len(def.Columns)),
	}
	for i, c := range def.Columns {
		res.Columns[i] = ColumnDDL{Name: c.Name, Define: c.Define}
	}

	return res, true
}

// SplitStatements splits a DDL script by ';' outside of 'strings',
// "identifiers", $$bodies$$ and comments. Leading comments are removed from
// every statement and empty statements are dropped.
func SplitStatements(script string) []string {
	parts := splitStatements(script)
	res := make([]string, 0, len(parts))
	for _, s := range parts {
		s, _ = trimLeadingComments(s)
		if s = strings.TrimSpace(s); s != "" {
			res = append(res, s)
		}
	}

	return res
}

// SplitTopLevel splits s by sep outside of brackets, 'strings', "identifiers",
// $$bodies$$ and comments.
func SplitTopLevel(s string, sep byte) []string {
	return splitTopLevel(s, sep)
}
