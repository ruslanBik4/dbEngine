// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package sqlite connects dbEngine to SQLite through the pure-Go driver
// modernc.org/sqlite (no CGO needed).
//
//	cfg := dbEngine.CfgDB{Url: "file:app.db", GetSchema: &struct{}{}}
//	db, err := dbEngine.NewDB(context.WithValue(ctx, dbEngine.DB_SETTING, cfg), sqlite.NewConn())
//
// The URL is a file name, a "file:" URI or "sqlite://path". Foreign keys are
// switched on for every connection, and a REGEXP function backed by Go's regexp
// package is registered, so the ~, ~*, $ and ^ filters of SQLBuilder work.
// An in-memory database (":memory:") belongs to one connection, so the pool is
// limited to one connection for it; "file:name?mode=memory&cache=shared" shares
// one in-memory database between connections.
package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"go/types"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"modernc.org/sqlite"

	"github.com/ruslanBik4/gotools/typesExt"
	"github.com/ruslanBik4/logs"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqldb"
)

// NewConn returns a connection for dbEngine.NewDB.
func NewConn() *sqldb.Conn {
	registerRegexp()
	return sqldb.NewConn(Driver{})
}

var (
	regexpOnce  sync.Once
	regexpCache sync.Map // pattern -> *regexp.Regexp
)

// registerRegexp adds regexp(pattern, value) used by "value REGEXP pattern".
func registerRegexp() {
	regexpOnce.Do(func() {
		_ = sqlite.RegisterDeterministicScalarFunction("regexp", 2,
			func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
				pattern, ok1 := args[0].(string)
				value, ok2 := text(args[1])
				if !ok1 || !ok2 {
					return nil, nil // NULL
				}

				re, ok := regexpCache.Load(pattern)
				if !ok {
					compiled, err := regexp.Compile(pattern)
					if err != nil {
						return nil, err
					}
					re, _ = regexpCache.LoadOrStore(pattern, compiled)
				}

				return re.(*regexp.Regexp).MatchString(value), nil
			})
	})
}

func text(v driver.Value) (string, bool) {
	switch s := v.(type) {
	case string:
		return s, true
	case []byte:
		return string(s), true
	case nil:
		return "", false
	default:
		return fmt.Sprint(s), true
	}
}

// Driver implements sqldb.Driver for SQLite.
type Driver struct{}

// Name of the database family.
func (Driver) Name() string { return "sqlite" }

// DriverName registered in database/sql.
func (Driver) DriverName() string { return "sqlite" }

// Dialect of SQLite.
func (Driver) Dialect() dbEngine.Dialect { return Dialect }

// Ident keeps identifiers as they are.
func (Driver) Ident(name string) string { return name }

// DSN accepts a file name, a file: URI or sqlite://path and turns on foreign keys.
func (Driver) DSN(raw string) (string, error) {
	dsn := strings.TrimPrefix(raw, "sqlite://")
	if dsn == "" {
		return "", fmt.Errorf("empty database file name")
	}
	for _, pragma := range []string{"foreign_keys(1)", "busy_timeout(5000)"} {
		if strings.Contains(dsn, "_pragma="+pragma[:strings.IndexByte(pragma, '(')]) {
			continue
		}
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		dsn += sep + "_pragma=" + pragma
	}

	return dsn, nil
}

// MaxOpenConns limits an in-memory database to one connection: every
// connection to ":memory:" would open its own empty database.
func (Driver) MaxOpenConns(dsn string) int {
	if strings.Contains(dsn, ":memory:") || strings.Contains(dsn, "mode=memory") {
		return 1
	}

	return 0
}

// Database returns "main".
func (Driver) Database(context.Context, sqldb.Querier) (string, error) { return "main", nil }

// Tables lists tables and views, without SQLite's internal ones.
func (Driver) Tables(ctx context.Context, db sqldb.Querier) ([]sqldb.TableInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT name, type FROM sqlite_schema
		WHERE type IN ('table', 'view') AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "sqlite: close rows")
		}
	}()

	var list []sqldb.TableInfo
	for rows.Next() {
		var t sqldb.TableInfo
		if err := rows.Scan(&t.Name, &t.Type); err != nil {
			return nil, err
		}
		list = append(list, t)
	}

	return list, rows.Err()
}

// Table reads columns, indexes and foreign keys with PRAGMA functions.
func (Driver) Table(ctx context.Context, db sqldb.Querier, name string) (*sqldb.TableInfo, error) {
	t := &sqldb.TableInfo{Name: name}
	var ddl sql.NullString
	err := db.QueryRowContext(ctx, `SELECT type, sql FROM sqlite_schema WHERE type IN ('table', 'view') AND name = ?`,
		name).Scan(&t.Type, &ddl)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, dbEngine.ErrNotFoundTable{Table: name}
		}
		return nil, err
	}

	if t.Columns, err = readColumns(ctx, db, name, ddl.String); err != nil {
		return nil, err
	}
	if t.Indexes, err = readIndexes(ctx, db, name); err != nil {
		return nil, err
	}

	return t, readForeignKeys(ctx, db, t)
}

var regTypeSize = regexp.MustCompile(`^([a-z ]+?)\s*\(\s*(\d+)(?:\s*,\s*(\d+))?\s*\)`)

func readColumns(ctx context.Context, db sqldb.Querier, table, ddl string) ([]sqldb.ColumnInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT name, type, "notnull", dflt_value, pk FROM pragma_table_xinfo(?)
		WHERE hidden IN (0, 2, 3) ORDER BY cid`, table)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "sqlite: close rows")
		}
	}()

	var (
		list []sqldb.ColumnInfo
		pks  int
	)
	for rows.Next() {
		var (
			c       sqldb.ColumnInfo
			notNull bool
			def     sql.NullString
			pk      int
		)
		if err := rows.Scan(&c.Name, &c.FullType, &notNull, &def, &pk); err != nil {
			return nil, err
		}
		c.FullType = strings.ToLower(c.FullType)
		c.Type = c.FullType
		if m := regTypeSize.FindStringSubmatch(c.FullType); m != nil {
			c.Type = m[1]
			c.MaxLength, _ = strconv.Atoi(m[2])
			c.Precision = c.MaxLength
			if m[3] != "" {
				c.Scale, _ = strconv.Atoi(m[3])
			}
		}
		c.Nullable = !notNull && pk == 0
		c.Primary = pk > 0
		if pk > 0 {
			pks++
		}
		if def.Valid {
			c.Default = def.String
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// a single INTEGER PRIMARY KEY is the rowid: it gets a value automatically
	if pks == 1 {
		for i := range list {
			if list[i].Primary && list[i].Type == "integer" {
				list[i].AutoIncrement = true
			}
		}
	}

	return list, nil
}

func readIndexes(ctx context.Context, db sqldb.Querier, table string) (dbEngine.Indexes, error) {
	rows, err := db.QueryContext(ctx, `SELECT il.name, il."unique", ii.name
		FROM pragma_index_list(?) il, pragma_index_info(il.name) ii
		WHERE ii.name IS NOT NULL
		ORDER BY il.origin = 'pk' DESC, il.name, ii.seqno`, table)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "sqlite: close rows")
		}
	}()

	var list dbEngine.Indexes
	for rows.Next() {
		var (
			name, column string
			unique       bool
		)
		if err := rows.Scan(&name, &unique, &column); err != nil {
			return nil, err
		}
		if len(list) == 0 || list.LastIndex().Name != name {
			list = append(list, &dbEngine.Index{Name: name, Unique: unique})
		}
		list.LastIndex().AddColumn(column)
	}

	return list, rows.Err()
}

func readForeignKeys(ctx context.Context, db sqldb.Querier, t *sqldb.TableInfo) error {
	if t.Type != "table" {
		return nil
	}

	rows, err := db.QueryContext(ctx, `SELECT "from", "table", coalesce("to", ''), on_update, on_delete
		FROM pragma_foreign_key_list(?)`, t.Name)
	if err != nil {
		return err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "sqlite: close rows")
		}
	}()

	for rows.Next() {
		var column string
		fk := &dbEngine.ForeignKey{}
		if err := rows.Scan(&column, &fk.Parent, &fk.Column, &fk.UpdateRule, &fk.DeleteRule); err != nil {
			return err
		}
		for i := range t.Columns {
			if t.Columns[i].Name == column {
				t.Columns[i].Foreign = fk
			}
		}
	}

	return rows.Err()
}

// Kind maps a declared SQLite type to a Go kind with SQLite's affinity rules.
func (Driver) Kind(c sqldb.ColumnInfo) types.BasicKind {
	t := c.Type
	switch {
	case t == "boolean" || t == "bool":
		return types.Bool
	case t == "date" || t == "datetime" || t == "timestamp" || t == "time":
		return typesExt.TStruct // time.Time
	case strings.Contains(t, "int"):
		return types.Int64
	case strings.Contains(t, "char") || strings.Contains(t, "clob") || strings.Contains(t, "text"):
		return types.String
	case strings.Contains(t, "blob") || t == "":
		return types.UnsafePointer // []byte
	case strings.Contains(t, "real") || strings.Contains(t, "float") || strings.Contains(t, "double"),
		strings.Contains(t, "numeric") || strings.Contains(t, "decimal"):
		return types.Float64
	default:
		return types.String
	}
}

// InsertID executes the INSERT and returns the rowid of the new row.
func (Driver) InsertID(ctx context.Context, db sqldb.Querier, query string, args []any, _ string) (int64, error) {
	res, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return -1, err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return 0, sql.ErrNoRows
	}

	return res.LastInsertId()
}
