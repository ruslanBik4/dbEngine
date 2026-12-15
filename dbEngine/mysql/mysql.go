// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package mysql connects dbEngine to MySQL and MariaDB through
// github.com/go-sql-driver/mysql.
//
//	cfg := dbEngine.CfgDB{
//		Url:       "mysql://user:pass@localhost:3306/app",
//		GetSchema: &struct{}{},
//	}
//	db, err := dbEngine.NewDB(context.WithValue(ctx, dbEngine.DB_SETTING, cfg), mysql.NewConn())
//
// The URL may also be a go-sql-driver DSN ("user:pass@tcp(localhost:3306)/app").
// parseTime=true is always set, so DATETIME and TIMESTAMP columns scan into time.Time.
//
// Tables, views, columns, indexes and foreign keys are read from
// information_schema; SQLBuilder output uses ? placeholders, LIMIT/OFFSET,
// REGEXP and INSERT ... ON DUPLICATE KEY UPDATE. Regular expression filters
// compare with utf8mb4 collations (utf8mb4_bin for ~, utf8mb4_general_ci for ~*).
package mysql

import (
	"context"
	"database/sql"
	"errors"
	"go/types"
	"net/url"
	"strings"

	driver "github.com/go-sql-driver/mysql"

	"github.com/ruslanBik4/logs"

	"github.com/ruslanBik4/gotools/typesExt"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqldb"
)

// NewConn returns a connection for dbEngine.NewDB.
func NewConn() *sqldb.Conn {
	return sqldb.NewConn(Driver{})
}

// Driver implements sqldb.Driver for MySQL and MariaDB.
type Driver struct{}

// Name of the database family.
func (Driver) Name() string { return "mysql" }

// DriverName registered in database/sql.
func (Driver) DriverName() string { return "mysql" }

// Dialect of MySQL.
func (Driver) Dialect() dbEngine.Dialect { return Dialect }

// Ident keeps identifiers as they are.
func (Driver) Ident(name string) string { return name }

// DSN accepts a mysql:// URL or a go-sql-driver DSN and sets parseTime=true.
func (Driver) DSN(raw string) (string, error) {
	cfg, err := parseURL(raw)
	if err != nil {
		return "", err
	}
	cfg.ParseTime = true

	return cfg.FormatDSN(), nil
}

func parseURL(raw string) (*driver.Config, error) {
	if !strings.HasPrefix(raw, "mysql://") && !strings.HasPrefix(raw, "mariadb://") {
		return driver.ParseDSN(raw)
	}

	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}

	cfg := driver.NewConfig()
	cfg.User = u.User.Username()
	cfg.Passwd, _ = u.User.Password()
	cfg.Net = "tcp"
	cfg.Addr = u.Host
	if u.Port() == "" {
		cfg.Addr += ":3306"
	}
	cfg.DBName = strings.TrimPrefix(u.Path, "/")
	if q := u.RawQuery; q != "" {
		// let the driver parse the remaining parameters
		withParams, err := driver.ParseDSN("/?" + q)
		if err != nil {
			return nil, err
		}
		withParams.User, withParams.Passwd, withParams.Net, withParams.Addr, withParams.DBName =
			cfg.User, cfg.Passwd, cfg.Net, cfg.Addr, cfg.DBName
		cfg = withParams
	}

	return cfg, nil
}

// Database returns the current database.
func (Driver) Database(ctx context.Context, db sqldb.Querier) (name string, err error) {
	err = db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&name)
	return
}

// Tables lists base tables and views of the current database.
func (Driver) Tables(ctx context.Context, db sqldb.Querier) ([]sqldb.TableInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT table_name, table_type, table_comment
		FROM information_schema.tables WHERE table_schema = DATABASE() ORDER BY table_name`)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "mysql: close rows")
		}
	}()

	var list []sqldb.TableInfo
	for rows.Next() {
		var t sqldb.TableInfo
		if err := rows.Scan(&t.Name, &t.Type, &t.Comment); err != nil {
			return nil, err
		}
		t.Type = tableType(t.Type)
		list = append(list, t)
	}

	return list, rows.Err()
}

func tableType(t string) string {
	if strings.Contains(strings.ToUpper(t), "VIEW") {
		return "view"
	}

	return "table"
}

// Table reads columns, indexes and foreign keys of a table.
func (d Driver) Table(ctx context.Context, db sqldb.Querier, name string) (*sqldb.TableInfo, error) {
	t := &sqldb.TableInfo{Name: name}
	err := db.QueryRowContext(ctx, `SELECT table_type, table_comment FROM information_schema.tables
		WHERE table_schema = DATABASE() AND table_name = ?`, name).Scan(&t.Type, &t.Comment)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, dbEngine.ErrNotFoundTable{Table: name}
		}
		return nil, err
	}
	t.Type = tableType(t.Type)

	if t.Columns, err = readColumns(ctx, db, name); err != nil {
		return nil, err
	}
	if t.Indexes, err = readIndexes(ctx, db, name); err != nil {
		return nil, err
	}

	return t, readForeignKeys(ctx, db, t)
}

func readColumns(ctx context.Context, db sqldb.Querier, table string) ([]sqldb.ColumnInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT column_name, data_type, column_type, is_nullable = 'YES',
			column_default, coalesce(character_maximum_length, 0), coalesce(numeric_precision, 0),
			coalesce(numeric_scale, 0), column_key = 'PRI', extra LIKE '%auto_increment%', column_comment
		FROM information_schema.columns
		WHERE table_schema = DATABASE() AND table_name = ?
		ORDER BY ordinal_position`, table)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "mysql: close rows")
		}
	}()

	var list []sqldb.ColumnInfo
	for rows.Next() {
		var (
			c   sqldb.ColumnInfo
			def sql.NullString
		)
		if err := rows.Scan(&c.Name, &c.Type, &c.FullType, &c.Nullable, &def, &c.MaxLength, &c.Precision,
			&c.Scale, &c.Primary, &c.AutoIncrement, &c.Comment); err != nil {
			return nil, err
		}
		c.Type = strings.ToLower(c.Type)
		if def.Valid {
			c.Default = def.String
		}
		list = append(list, c)
	}

	return list, rows.Err()
}

func readIndexes(ctx context.Context, db sqldb.Querier, table string) (dbEngine.Indexes, error) {
	rows, err := db.QueryContext(ctx, `SELECT index_name, non_unique = 0, column_name
		FROM information_schema.statistics
		WHERE table_schema = DATABASE() AND table_name = ? AND column_name IS NOT NULL
		ORDER BY index_name = 'PRIMARY' DESC, index_name, seq_in_index`, table)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "mysql: close rows")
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
	rows, err := db.QueryContext(ctx, `SELECT k.column_name, k.referenced_table_name, k.referenced_column_name,
			r.update_rule, r.delete_rule
		FROM information_schema.key_column_usage k
			JOIN information_schema.referential_constraints r
				ON r.constraint_schema = k.constraint_schema AND r.constraint_name = k.constraint_name
		WHERE k.table_schema = DATABASE() AND k.table_name = ? AND k.referenced_table_name IS NOT NULL`, t.Name)
	if err != nil {
		return err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "mysql: close rows")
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

// Kind maps a MySQL column type to a Go kind.
func (Driver) Kind(c sqldb.ColumnInfo) types.BasicKind {
	unsigned := strings.Contains(c.FullType, "unsigned")
	switch c.Type {
	case "tinyint":
		if c.FullType == "tinyint(1)" {
			return types.Bool
		}
		if unsigned {
			return types.Uint8
		}
		return types.Int8
	case "bool", "boolean":
		return types.Bool
	case "smallint", "year":
		if unsigned {
			return types.Uint16
		}
		return types.Int16
	case "mediumint", "int", "integer":
		if unsigned {
			return types.Uint32
		}
		return types.Int32
	case "bigint":
		if unsigned {
			return types.Uint64
		}
		return types.Int64
	case "float":
		return types.Float32
	case "double", "real", "decimal", "numeric":
		return types.Float64
	case "char", "varchar", "text", "tinytext", "mediumtext", "longtext", "enum", "set", "json":
		return types.String
	case "binary", "varbinary", "blob", "tinyblob", "mediumblob", "longblob", "bit":
		return types.UnsafePointer // []byte
	case "date", "datetime", "timestamp", "time":
		return typesExt.TStruct // time.Time
	default:
		return types.String
	}
}

// InsertID executes the INSERT and returns LAST_INSERT_ID().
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
