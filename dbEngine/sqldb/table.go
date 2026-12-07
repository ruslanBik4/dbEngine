// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sqldb

import (
	"context"
	"database/sql"

	"github.com/pkg/errors"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

// Table implements dbEngine.Table for the databases of this package.
type Table struct {
	conn    *Conn
	name    string
	typ     string
	comment string
	columns []*Column
	indexes dbEngine.Indexes
}

// Dialect of the table's database; dbEngine.SQLBuilder writes SQL for it.
func (t *Table) Dialect() dbEngine.Dialect { return t.conn.Dialect() }

// Conn of the table.
func (t *Table) Conn() *Conn { return t.conn }

// Name of table.
func (t *Table) Name() string { return t.name }

// Type is "table" or "view".
func (t *Table) Type() string { return t.typ }

// Comment of table.
func (t *Table) Comment() string { return t.comment }

// Columns of table.
func (t *Table) Columns() []dbEngine.Column {
	res := make([]dbEngine.Column, len(t.columns))
	for i, col := range t.columns {
		res[i] = col
	}

	return res
}

// FindColumn returns the column name or nil.
func (t *Table) FindColumn(name string) dbEngine.Column {
	for _, col := range t.columns {
		if col.Name() == name {
			return col
		}
	}

	return nil
}

// FindIndex returns the index name or nil.
func (t *Table) FindIndex(name string) *dbEngine.Index {
	for _, ind := range t.indexes {
		if ind.Name == name {
			return ind
		}
	}

	return nil
}

// Indexes of table.
func (t *Table) Indexes() dbEngine.Indexes { return t.indexes }

// GetColumns reads columns and indexes of the table from the database.
func (t *Table) GetColumns(ctx context.Context, _ map[string]dbEngine.Types) error {
	info, err := t.conn.driver.Table(ctx, t.conn.DB, t.name)
	if err != nil {
		return errors.Wrap(err, "read table "+t.name)
	}

	if info.Type != "" {
		t.typ = info.Type
	}
	if info.Comment != "" {
		t.comment = info.Comment
	}

	t.columns = make([]*Column, len(info.Columns))
	for i, ci := range info.Columns {
		t.columns[i] = newColumn(ci, t.conn.driver.Kind(ci), t)
	}
	t.indexes = info.Indexes

	return nil
}

// ReReadColumn reads the schema again and returns column name.
func (t *Table) ReReadColumn(ctx context.Context, name string) dbEngine.Column {
	if err := t.GetColumns(ctx, nil); err != nil {
		return nil
	}

	return t.FindColumn(name)
}

// build runs the SQL builder and adapts its result to the dialect.
func (t *Table) build(kind string, options []dbEngine.BuildSqlOptions) (string, []any, error) {
	b, err := dbEngine.NewSQLBuilder(t, options...)
	if err != nil {
		return "", nil, errors.Wrap(err, "setOption")
	}

	var query string
	switch kind {
	case "select":
		query, err = b.SelectSql()
	case "insert":
		query, err = b.InsertSql()
	case "update":
		query, err = b.UpdateSql()
	case "upsert":
		query, err = b.UpsertSql()
	case "delete":
		query, err = b.DeleteSql()
	}
	if err != nil {
		return "", nil, err
	}

	query, args := t.Dialect().Rebind(query, b.Args)

	return query, args, nil
}

// BuildSelect returns the SELECT the options describe, in the table's dialect, with its arguments.
func (t *Table) BuildSelect(options ...dbEngine.BuildSqlOptions) (string, []any, error) {
	return t.build("select", options)
}

func (t *Table) exec(ctx context.Context, kind string, options []dbEngine.BuildSqlOptions) (int64, error) {
	query, args, err := t.build(kind, options)
	if err != nil {
		return 0, err
	}

	res, err := t.conn.ExecContext(ctx, query, args...)
	if err != nil {
		return -1, errors.Wrap(err, query)
	}

	return res.RowsAffected()
}

// Insert adds a row. For a table with an auto increment primary key it
// returns the new id, otherwise the number of inserted rows.
func (t *Table) Insert(ctx context.Context, options ...dbEngine.BuildSqlOptions) (int64, error) {
	query, args, err := t.build("insert", options)
	if err != nil {
		return 0, err
	}

	if id := t.autoIncrementColumn(); id != nil {
		n, err := t.conn.driver.InsertID(ctx, t.conn.DB, query, args, id.Name())
		if errors.Is(err, sql.ErrNoRows) { // ignored conflict
			return 0, nil
		}
		return n, errors.Wrap(err, query)
	}

	res, err := t.conn.ExecContext(ctx, query, args...)
	if err != nil {
		return -1, errors.Wrap(err, query)
	}

	return res.RowsAffected()
}

func (t *Table) autoIncrementColumn() *Column {
	for _, col := range t.columns {
		if col.Primary() && col.AutoIncrement() {
			return col
		}
	}

	return nil
}

// Update changes rows and returns how many.
func (t *Table) Update(ctx context.Context, options ...dbEngine.BuildSqlOptions) (int64, error) {
	return t.exec(ctx, "update", options)
}

// Upsert inserts a row or updates the existing one with the same primary key
// (or first unique index) and returns the number of affected rows as the
// driver reports it.
func (t *Table) Upsert(ctx context.Context, options ...dbEngine.BuildSqlOptions) (int64, error) {
	return t.exec(ctx, "upsert", options)
}

// Delete removes rows and returns how many.
func (t *Table) Delete(ctx context.Context, options ...dbEngine.BuildSqlOptions) (int64, error) {
	return t.exec(ctx, "delete", options)
}

// Select runs the query and discards the rows (kept for interface compatibility).
func (t *Table) Select(ctx context.Context, options ...dbEngine.BuildSqlOptions) error {
	return t.SelectAndRunEach(ctx, nil, options...)
}

// SelectAndScanEach scans every row into row and calls each.
func (t *Table) SelectAndScanEach(ctx context.Context, each func() error, row dbEngine.RowScanner,
	options ...dbEngine.BuildSqlOptions) error {
	query, args, err := t.build("select", options)
	if err != nil {
		return err
	}

	return scanEach(ctx, t.conn.DB, t.conn.driver, each, row, query, args)
}

// SelectOneAndScan scans the first row into row (see Conn.SelectOneAndScan).
func (t *Table) SelectOneAndScan(ctx context.Context, row any, options ...dbEngine.BuildSqlOptions) error {
	query, args, err := t.build("select", options)
	if err != nil {
		return err
	}

	return selectOne(ctx, t.conn.DB, t.conn.driver, row, query, args)
}

// SelectAndRunEach calls each with the values of every row.
func (t *Table) SelectAndRunEach(ctx context.Context, each dbEngine.FncEachRow, options ...dbEngine.BuildSqlOptions) error {
	query, args, err := t.build("select", options)
	if err != nil {
		return err
	}

	return runEach(ctx, t.conn.DB, t.conn.driver, each, query, args)
}
