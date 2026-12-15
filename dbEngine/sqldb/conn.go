// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sqldb

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/pkg/errors"
	"github.com/ruslanBik4/logs"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

// Conn implements dbEngine.Connection over database/sql for a Driver.
// The embedded *sql.DB gives access to transactions and pool settings.
type Conn struct {
	*sql.DB
	driver       Driver
	lastAffected atomic.Int64
}

// NewConn returns an unconnected Conn; dbEngine.NewDB (or InitConn) opens it.
func NewConn(driver Driver) *Conn {
	return &Conn{driver: driver}
}

// Driver of the connection.
func (c *Conn) Driver() Driver { return c.driver }

// Dialect of the connection.
func (c *Conn) Dialect() dbEngine.Dialect { return c.driver.Dialect() }

// SupportsMigrations reports false: DDL-file migrations are PostgreSQL only.
func (c *Conn) SupportsMigrations() bool { return false }

// InitConn opens the database and checks the connection.
func (c *Conn) InitConn(ctx context.Context, dbURL string) error {
	dsn, err := c.driver.DSN(dbURL)
	if err != nil {
		return errors.Wrap(err, c.driver.Name()+": connection string")
	}

	db, err := sql.Open(c.driver.DriverName(), dsn)
	if err != nil {
		return errors.Wrap(err, c.driver.Name()+": open")
	}

	if d, ok := c.driver.(interface{ MaxOpenConns(dsn string) int }); ok {
		if n := d.MaxOpenConns(dsn); n > 0 {
			db.SetMaxOpenConns(n)
		}
	}

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return errors.Wrap(err, c.driver.Name()+": ping")
	}
	c.DB = db

	return nil
}

// GetSchema reads tables and views; routines and user types are not read for these databases.
func (c *Conn) GetSchema(ctx context.Context, cfg *dbEngine.CfgDB) (map[string]*string, map[string]dbEngine.Table,
	map[string]dbEngine.Routine, map[string]dbEngine.Types, error) {
	name, err := c.driver.Database(ctx, c.DB)
	if err != nil {
		return nil, nil, nil, nil, errors.Wrap(err, "read database name")
	}

	list, err := c.driver.Tables(ctx, c.DB)
	if err != nil {
		return nil, nil, nil, nil, errors.Wrap(err, "read tables")
	}

	excluded, err := excludedRegexp(cfg)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	tables := make(map[string]dbEngine.Table, len(list))
	for _, info := range list {
		if excluded != nil && excluded.MatchString(info.Name) {
			continue
		}

		t := &Table{conn: c, name: info.Name, typ: info.Type, comment: info.Comment}
		if err := t.GetColumns(ctx, nil); err != nil {
			return nil, nil, nil, nil, err
		}
		tables[info.Name] = t
	}

	schema := name
	database := map[string]*string{"db_name": &name, "db_schema": &schema}

	return database, tables, map[string]dbEngine.Routine{}, map[string]dbEngine.Types{}, nil
}

func excludedRegexp(cfg *dbEngine.CfgDB) (*regexp.Regexp, error) {
	if cfg == nil || len(cfg.Excluded) == 0 {
		return nil, nil
	}

	re, err := regexp.Compile("(" + strings.Join(cfg.Excluded, ")|(") + ")")
	if err != nil {
		return nil, errors.Wrap(err, "CfgDB.Excluded")
	}

	return re, nil
}

// GetRoutines returns an empty map: stored routines are read only for PostgreSQL.
func (c *Conn) GetRoutines(context.Context, map[string]dbEngine.Types, map[string]dbEngine.Table,
	*dbEngine.CfgDB) (map[string]dbEngine.Routine, error) {
	return map[string]dbEngine.Routine{}, nil
}

// GetStat returns pool statistics.
func (c *Conn) GetStat() string {
	s := c.Stats()
	return fmt.Sprintf("open: %d, in use: %d, idle: %d, wait count: %d, wait duration: %s",
		s.OpenConnections, s.InUse, s.Idle, s.WaitCount, s.WaitDuration)
}

// ExecDDL executes sql (in the database's own syntax and placeholders).
func (c *Conn) ExecDDL(ctx context.Context, query string, args ...any) error {
	res, err := c.ExecContext(ctx, query, args...)
	if err != nil {
		return errors.Wrap(err, query)
	}

	if n, err := res.RowsAffected(); err == nil {
		c.lastAffected.Store(n)
	}

	return nil
}

// NewTable returns a table object without reading its columns (see NewTableWithCheck).
func (c *Conn) NewTable(name, typ string) dbEngine.Table {
	return &Table{conn: c, name: name, typ: typ}
}

// NewTableWithCheck reads the table from the schema.
func (c *Conn) NewTableWithCheck(ctx context.Context, name string) (*Table, error) {
	t := &Table{conn: c, name: name}
	if err := t.GetColumns(ctx, nil); err != nil {
		return nil, err
	}

	return t, nil
}

// LastRowAffected returns the number of rows changed by the last ExecDDL.
func (c *Conn) LastRowAffected() int64 { return c.lastAffected.Load() }

// SelectOneAndScan scans the first row into rowValues: a dbEngine.RowScanner,
// a []any of pointers, a *map[string]any or a single pointer.
func (c *Conn) SelectOneAndScan(ctx context.Context, rowValues any, query string, args ...any) error {
	return selectOne(ctx, c.DB, c.driver, rowValues, query, args)
}

// SelectAndScanEach scans every row into rowValue and calls each.
func (c *Conn) SelectAndScanEach(ctx context.Context, each func() error, rowValue dbEngine.RowScanner,
	query string, args ...any) error {
	return scanEach(ctx, c.DB, c.driver, each, rowValue, query, args)
}

// SelectAndRunEach calls each with the values of every row.
func (c *Conn) SelectAndRunEach(ctx context.Context, each dbEngine.FncEachRow, query string, args ...any) error {
	return runEach(ctx, c.DB, c.driver, each, query, args)
}

// SelectAndPerformRaw calls each with the undecoded values of every row.
func (c *Conn) SelectAndPerformRaw(ctx context.Context, each dbEngine.FncRawRow, query string, args ...any) error {
	rows, err := c.QueryContext(ctx, query, args...)
	if err != nil {
		return errors.Wrap(err, query)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "sqldb: close rows")
		}
	}()

	columns, err := resultColumns(c.driver, rows)
	if err != nil {
		return err
	}

	raw := make([]sql.RawBytes, len(columns))
	dest := make([]any, len(columns))
	for i := range raw {
		dest[i] = &raw[i]
	}

	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		values := make([][]byte, len(raw))
		for i, v := range raw {
			values[i] = v
		}
		if err := each(values, columns); err != nil {
			return err
		}
	}

	return rows.Err()
}

// SelectToMap returns the first row as a map (nil when there are no rows).
func (c *Conn) SelectToMap(ctx context.Context, query string, args ...any) (map[string]any, error) {
	var res map[string]any
	err := runEach(ctx, c.DB, c.driver, func(values []any, columns []dbEngine.Column) error {
		if res == nil {
			res = rowToMap(values, columns)
		}
		return nil
	}, query, args)

	return res, err
}

// SelectToMaps returns all rows as maps.
func (c *Conn) SelectToMaps(ctx context.Context, query string, args ...any) ([]map[string]any, error) {
	res := make([]map[string]any, 0)
	err := runEach(ctx, c.DB, c.driver, func(values []any, columns []dbEngine.Column) error {
		res = append(res, rowToMap(values, columns))
		return nil
	}, query, args)

	return res, err
}

// SelectToMultiDimension returns all rows as slices plus the result columns.
func (c *Conn) SelectToMultiDimension(ctx context.Context, query string, args ...any) ([][]any, []dbEngine.Column, error) {
	var (
		res  = make([][]any, 0)
		cols []dbEngine.Column
	)
	err := runEach(ctx, c.DB, c.driver, func(values []any, columns []dbEngine.Column) error {
		res = append(res, values)
		cols = columns
		return nil
	}, query, args)

	return res, cols, err
}

func rowToMap(values []any, columns []dbEngine.Column) map[string]any {
	m := make(map[string]any, len(columns))
	for i, col := range columns {
		m[col.Name()] = values[i]
	}

	return m
}
