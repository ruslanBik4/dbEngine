// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package oracle connects dbEngine to Oracle Database (12c or newer) through the
// pure-Go driver github.com/sijms/go-ora/v2 (no Oracle client needed).
//
//	cfg := dbEngine.CfgDB{
//		Url:       "oracle://user:pass@localhost:1521/FREEPDB1",
//		GetSchema: &struct{}{},
//	}
//	db, err := dbEngine.NewDB(context.WithValue(ctx, dbEngine.DB_SETTING, cfg), oracle.NewConn())
//
// Tables and views of the connected user's schema are read. Oracle keeps
// unquoted identifiers in upper case; dbEngine shows them in lower case
// (USERS.EMAIL becomes users.email) and writes them unquoted, so Oracle resolves
// them as usual. Identifiers created in quotes with mixed case are kept as is.
//
// SQLBuilder output uses :1, :2 placeholders, OFFSET ... ROWS FETCH NEXT ... ROWS
// ONLY, REGEXP_LIKE and MERGE for Upsert. Insert into a table with an identity
// primary key returns the new id with RETURNING ... INTO.
package oracle

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"go/types"
	"strings"

	"github.com/ruslanBik4/logs"
	_ "github.com/sijms/go-ora/v2" // registers the "oracle" database/sql driver

	"github.com/ruslanBik4/gotools/typesExt"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqldb"
)

// NewConn returns a connection for dbEngine.NewDB.
func NewConn() *sqldb.Conn {
	return sqldb.NewConn(Driver{})
}

// Driver implements sqldb.Driver for Oracle.
type Driver struct{}

// Name of the database family.
func (Driver) Name() string { return "oracle" }

// DriverName registered in database/sql.
func (Driver) DriverName() string { return "oracle" }

// Dialect of Oracle.
func (Driver) Dialect() dbEngine.Dialect { return Dialect }

// DSN expects a go-ora URL: oracle://user:password@host:port/service.
func (Driver) DSN(raw string) (string, error) {
	if !strings.HasPrefix(raw, "oracle://") {
		return "", fmt.Errorf("expected oracle://user:password@host:port/service, got %q", raw)
	}

	return raw, nil
}

// Ident shows upper-case Oracle names in lower case.
func (Driver) Ident(name string) string {
	if name == strings.ToUpper(name) {
		return strings.ToLower(name)
	}

	return name
}

// dbName converts a dbEngine name back to the form stored in the data dictionary.
func dbName(name string) string {
	if name == strings.ToLower(name) {
		return strings.ToUpper(name)
	}

	return name
}

// Database returns the current schema.
func (d Driver) Database(ctx context.Context, db sqldb.Querier) (string, error) {
	var name string
	err := db.QueryRowContext(ctx, `SELECT SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') FROM dual`).Scan(&name)

	return d.Ident(name), err
}

// Tables lists the tables and views of the current user.
func (d Driver) Tables(ctx context.Context, db sqldb.Querier) ([]sqldb.TableInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT t.table_name, 'table', coalesce(c.comments, ' ')
			FROM user_tables t LEFT JOIN user_tab_comments c ON c.table_name = t.table_name
			WHERE t.nested = 'NO' AND t.secondary = 'N' AND t.table_name NOT LIKE 'BIN$%'
		UNION ALL
		SELECT v.view_name, 'view', coalesce(c.comments, ' ')
			FROM user_views v LEFT JOIN user_tab_comments c ON c.table_name = v.view_name
		ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "oracle: close rows")
		}
	}()

	var list []sqldb.TableInfo
	for rows.Next() {
		var t sqldb.TableInfo
		if err := rows.Scan(&t.Name, &t.Type, &t.Comment); err != nil {
			return nil, err
		}
		t.Name, t.Comment = d.Ident(t.Name), strings.TrimSpace(t.Comment)
		list = append(list, t)
	}

	return list, rows.Err()
}

// Table reads columns, indexes and foreign keys of a table or view.
func (d Driver) Table(ctx context.Context, db sqldb.Querier, name string) (*sqldb.TableInfo, error) {
	t := &sqldb.TableInfo{Name: name}
	err := db.QueryRowContext(ctx, `SELECT o.object_type, coalesce(c.comments, ' ')
		FROM user_objects o LEFT JOIN user_tab_comments c ON c.table_name = o.object_name
		WHERE o.object_name = :1 AND o.object_type IN ('TABLE', 'VIEW')`, dbName(name)).Scan(&t.Type, &t.Comment)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, dbEngine.ErrNotFoundTable{Table: name}
		}
		return nil, err
	}
	t.Type, t.Comment = strings.ToLower(t.Type), strings.TrimSpace(t.Comment)

	if t.Columns, err = d.readColumns(ctx, db, name); err != nil {
		return nil, err
	}
	if t.Indexes, err = d.readIndexes(ctx, db, name); err != nil {
		return nil, err
	}

	return t, d.readForeignKeys(ctx, db, t)
}

func (d Driver) readColumns(ctx context.Context, db sqldb.Querier, table string) ([]sqldb.ColumnInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT c.column_name, c.data_type, c.char_length,
			coalesce(c.data_precision, -1), coalesce(c.data_scale, -1), c.nullable, c.identity_column,
			c.data_default, coalesce(m.comments, ' '),
			CASE WHEN EXISTS (SELECT 1 FROM user_constraints k JOIN user_cons_columns kc
					ON kc.constraint_name = k.constraint_name
				WHERE k.table_name = c.table_name AND k.constraint_type = 'P'
					AND kc.column_name = c.column_name) THEN 'Y' ELSE 'N' END
		FROM user_tab_columns c
			LEFT JOIN user_col_comments m ON m.table_name = c.table_name AND m.column_name = c.column_name
		WHERE c.table_name = :1
		ORDER BY c.column_id`, dbName(table))
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "oracle: close rows")
		}
	}()

	var list []sqldb.ColumnInfo
	for rows.Next() {
		var (
			c                           sqldb.ColumnInfo
			nullable, identity, primary string
			def                         sql.NullString
		)
		if err := rows.Scan(&c.Name, &c.FullType, &c.MaxLength, &c.Precision, &c.Scale, &nullable, &identity,
			&def, &c.Comment, &primary); err != nil {
			return nil, err
		}
		c.Name, c.Comment = d.Ident(c.Name), strings.TrimSpace(c.Comment)
		c.FullType = strings.ToLower(c.FullType)
		c.Type = c.FullType
		if i := strings.IndexByte(c.Type, '('); i > 0 { // timestamp(6) with time zone
			c.Type = strings.TrimSpace(c.Type[:i] + c.Type[strings.IndexByte(c.Type, ')')+1:])
		}
		c.Nullable = nullable == "Y"
		c.AutoIncrement = identity == "YES"
		c.Primary = primary == "Y"
		if v := strings.TrimSpace(def.String); def.Valid && v != "" && !strings.EqualFold(v, "null") {
			c.Default = v
		}
		list = append(list, c)
	}

	return list, rows.Err()
}

func (d Driver) readIndexes(ctx context.Context, db sqldb.Querier, table string) (dbEngine.Indexes, error) {
	rows, err := db.QueryContext(ctx, `SELECT i.index_name, i.uniqueness, c.column_name
		FROM user_indexes i JOIN user_ind_columns c ON c.index_name = i.index_name
		WHERE i.table_name = :1
		ORDER BY i.index_name, c.column_position`, dbName(table))
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "oracle: close rows")
		}
	}()

	var list dbEngine.Indexes
	for rows.Next() {
		var name, uniqueness, column string
		if err := rows.Scan(&name, &uniqueness, &column); err != nil {
			return nil, err
		}
		name = d.Ident(name)
		if len(list) == 0 || list.LastIndex().Name != name {
			list = append(list, &dbEngine.Index{Name: name, Unique: uniqueness == "UNIQUE"})
		}
		list.LastIndex().AddColumn(d.Ident(column))
	}

	return list, rows.Err()
}

func (d Driver) readForeignKeys(ctx context.Context, db sqldb.Querier, t *sqldb.TableInfo) error {
	rows, err := db.QueryContext(ctx, `SELECT cc.column_name, pc.table_name, pc.column_name, c.delete_rule
		FROM user_constraints c
			JOIN user_cons_columns cc ON cc.constraint_name = c.constraint_name
			JOIN user_cons_columns pc ON pc.constraint_name = c.r_constraint_name AND pc.position = cc.position
		WHERE c.table_name = :1 AND c.constraint_type = 'R'`, dbName(t.Name))
	if err != nil {
		return err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "oracle: close rows")
		}
	}()

	for rows.Next() {
		var column string
		fk := &dbEngine.ForeignKey{UpdateRule: "NO ACTION"}
		if err := rows.Scan(&column, &fk.Parent, &fk.Column, &fk.DeleteRule); err != nil {
			return err
		}
		column, fk.Parent, fk.Column = d.Ident(column), d.Ident(fk.Parent), d.Ident(fk.Column)
		for i := range t.Columns {
			if t.Columns[i].Name == column {
				t.Columns[i].Foreign = fk
			}
		}
	}

	return rows.Err()
}

// Kind maps an Oracle column type to a Go kind.
func (Driver) Kind(c sqldb.ColumnInfo) types.BasicKind {
	switch t := c.Type; {
	case t == "number" || t == "integer" || t == "int" || t == "smallint":
		switch {
		case c.AutoIncrement || (c.Primary && c.Scale <= 0):
			// identity columns and NUMBER keys hold whole numbers
			return types.Int64
		case c.Scale == 0 && c.Precision > 0 && c.Precision <= 9:
			return types.Int32
		case c.Scale == 0:
			// NUMBER(p,0) and INTEGER (precision unknown in the dictionary)
			return types.Int64
		default:
			return types.Float64
		}
	case t == "float" || t == "binary_double" || t == "decimal":
		return types.Float64
	case t == "binary_float":
		return types.Float32
	case t == "boolean":
		return types.Bool
	case t == "date" || strings.HasPrefix(t, "timestamp"):
		return typesExt.TStruct // time.Time
	case t == "raw" || t == "long raw" || t == "blob":
		return types.UnsafePointer // []byte
	default: // varchar2, nvarchar2, char, nchar, clob, nclob, long, rowid ...
		return types.String
	}
}

// InsertID adds RETURNING ... INTO to the INSERT and returns the new id.
// A MERGE (InsertOnConflictDoNothing) returns 0 and no id.
func (Driver) InsertID(ctx context.Context, db sqldb.Querier, query string, args []any, idColumn string) (int64, error) {
	if strings.HasPrefix(query, "MERGE") {
		res, err := db.ExecContext(ctx, query, args...)
		if err != nil {
			return -1, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return 0, sql.ErrNoRows
		}
		return 0, nil
	}

	var id int64
	query = fmt.Sprintf("%s RETURNING %s INTO :%d", query, idColumn, len(args)+1)
	if _, err := db.ExecContext(ctx, query, append(args, sql.Out{Dest: &id})...); err != nil {
		return -1, err
	}

	return id, nil
}
