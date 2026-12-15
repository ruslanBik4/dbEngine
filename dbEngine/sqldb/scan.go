// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sqldb

import (
	"context"
	"database/sql"
	"go/types"
	"strconv"

	"github.com/pkg/errors"
	"github.com/ruslanBik4/logs"

	"github.com/ruslanBik4/gotools/typesExt"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

func resultColumns(driver Driver, rows *sql.Rows) ([]dbEngine.Column, error) {
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}

	columns := make([]dbEngine.Column, len(types))
	for i, ct := range types {
		columns[i] = newResultColumn(driver, ct)
	}

	return columns, nil
}

// runEach scans every row into plain Go values and calls each.
func runEach(ctx context.Context, db Querier, driver Driver, each dbEngine.FncEachRow, query string, args []any) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return errors.Wrap(err, query)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "sqldb: close rows")
		}
	}()

	columns, err := resultColumns(driver, rows)
	if err != nil {
		return err
	}

	for rows.Next() {
		values := make([]any, len(columns))
		dest := make([]any, len(columns))
		for i := range values {
			dest[i] = &values[i]
		}

		if err := rows.Scan(dest...); err != nil {
			return errors.Wrap(err, query)
		}

		for i, col := range columns {
			values[i] = normalize(values[i], col.BasicType())
		}

		if each != nil {
			if err := each(values, columns); err != nil {
				return err
			}
		}
	}

	return rows.Err()
}

// normalize turns driver values into the Go type of the column kind:
// text that drivers return as []byte becomes string.
func normalize(v any, kind types.BasicKind) any {
	b, ok := v.([]byte)
	if !ok {
		return v
	}

	info := basicInfo(kind)

	s := string(b)
	switch {
	case kind == types.String, kind == typesExt.TStruct:
		return s
	case info&types.IsFloat != 0:
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f
		}
	case info&types.IsUnsigned != 0:
		if n, err := strconv.ParseUint(s, 10, 64); err == nil {
			return n
		}
	case info&types.IsInteger != 0:
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n
		}
	default:
		return v
	}

	return s
}

// scanEach scans every row into the fields of row and calls each.
func scanEach(ctx context.Context, db Querier, driver Driver, each func() error, row dbEngine.RowScanner,
	query string, args []any) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return errors.Wrap(err, query)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "sqldb: close rows")
		}
	}()

	columns, err := resultColumns(driver, rows)
	if err != nil {
		return err
	}

	for rows.Next() {
		if err := rows.Scan(fieldsOf(row, columns)...); err != nil {
			return errors.Wrap(err, query)
		}

		if each != nil {
			if err := each(); err != nil {
				return err
			}
		}
	}

	return rows.Err()
}

// fieldsOf asks row for scan destinations; columns it does not know are skipped.
func fieldsOf(row dbEngine.RowScanner, columns []dbEngine.Column) []any {
	fields := row.GetFields(columns)
	for i := range fields {
		if fields[i] == nil {
			fields[i] = new(any)
		}
	}

	return fields
}

// selectOne scans the first row into dest.
func selectOne(ctx context.Context, db Querier, driver Driver, dest any, query string, args []any) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return errors.Wrap(err, query)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			logs.ErrorLog(err, "sqldb: close rows")
		}
	}()

	columns, err := resultColumns(driver, rows)
	if err != nil {
		return err
	}

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return sql.ErrNoRows
	}

	switch d := dest.(type) {
	case dbEngine.RowScanner:
		err = rows.Scan(fieldsOf(d, columns)...)

	case []any:
		err = rows.Scan(d...)

	case *map[string]any:
		values := make([]any, len(columns))
		ptrs := make([]any, len(columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err = rows.Scan(ptrs...); err == nil {
			for i, col := range columns {
				values[i] = normalize(values[i], col.BasicType())
			}
			*d = rowToMap(values, columns)
		}

	default:
		err = rows.Scan(dest)
	}
	if err != nil {
		return errors.Wrap(err, query)
	}

	return rows.Close()
}

// basicInfo returns the info of a go/types kind; 0 for kinds outside go/types
// (typesExt uses negative values for time, maps and arrays).
func basicInfo(kind types.BasicKind) types.BasicInfo {
	if kind >= 0 && int(kind) < len(types.Typ) && types.Typ[kind] != nil {
		return types.Typ[kind].Info()
	}

	return 0
}
