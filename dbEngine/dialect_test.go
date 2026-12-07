// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dbEngine

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpsertSql_conflictTargetFromInsertedColumns(t *testing.T) {
	table := NewTableString("products", "", SimpleColumns("id", "sku", "title"),
		Indexes{
			{Name: "products_pkey", Unique: true, Columns: []string{"id"}},
			{Name: "products_sku", Unique: true, Columns: []string{"sku"}},
		}, nil)

	b, err := NewSQLBuilder(table, Columns("sku", "title"), Values("MS-02", "Mouse"))
	require.NoError(t, err)
	sql, err := b.UpsertSql()
	require.NoError(t, err)
	assert.Equal(t, "INSERT INTO products(sku,title) VALUES ($1,$2) ON CONFLICT (sku) DO UPDATE SET title=EXCLUDED.title", sql)
}

func TestRebindPositional(t *testing.T) {
	for _, tc := range []struct {
		sql, want string
		args      []any
		wantArgs  []any
	}{
		{"a=$1 AND b=$2", "a=? AND b=?", []any{1, 2}, []any{1, 2}},
		{"(a >= $1 OR b = $1) AND c=$2", "(a >= ? OR b = ?) AND c=?", []any{1, "x"}, []any{1, 1, "x"}},
		{"id=ANY($1) AND n=$2", "id IN (?, ?, ?) AND n=?", []any{[]int{1, 2, 3}, "x"}, []any{1, 2, 3, "x"}},
		{"id=ANY($1)", "id IN (NULL)", []any{[]string{}}, []any{}},
		{"b=$1", "b=?", []any{[]byte("raw")}, []any{[]byte("raw")}},
		{"s ~ concat('.*', $1, '$') AND \"a$1\"=$2", "s ~ concat('.*', ?, '$') AND \"a$1\"=?", []any{"x", 2}, []any{"x", 2}},
		{"t='it''s $1' AND v=$1", "t='it''s $1' AND v=?", []any{5}, []any{5}},
	} {
		sql, args := RebindPositional(tc.sql, tc.args, true, func(int) string { return "?" })
		assert.Equal(t, tc.want, sql, tc.sql)
		assert.Equal(t, tc.wantArgs, args, tc.sql)
	}
}

func TestPostgreSQLDialectKeepsSQL(t *testing.T) {
	sql, args := PostgreSQL.Rebind("a=$1 AND b=ANY($2)", []any{1, []int{2}})
	assert.Equal(t, "a=$1 AND b=ANY($2)", sql)
	assert.Equal(t, []any{1, []int{2}}, args)
}
