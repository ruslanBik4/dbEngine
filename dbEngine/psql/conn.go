// Copyright 2020 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package psql

import (
	"context"
	"fmt"
	"go/types"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/tracelog"
	"github.com/pkg/errors"
	"github.com/valyala/fasthttp"

	"github.com/ruslanBik4/dbEngine/dbEngine/csv"
	"github.com/ruslanBik4/gotools/typesExt"
	"github.com/ruslanBik4/logs"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

type FncConn func(context.Context, *pgx.Conn) error
type FncAcqu func(context.Context, *pgx.Conn) bool

// BuildRouteOptions implement 'Functional Option' pattern for ApiRoute settings
type BuildConnOptions func(route *Conn)

// AfterConnect set custom AfterConnect method on ApiRoute
func AfterConnect(fnc FncConn) BuildConnOptions {
	return func(c *Conn) {
		c.AfterConnect = fnc
	}
}

// BeforeAcquire set same custom method on ApiRoute
func BeforeAcquire(fnc FncAcqu) BuildConnOptions {
	return func(c *Conn) {
		c.BeforeAcquire = fnc
	}
}

// ChannelHandler set same custom method on ApiRoute
func ChannelHandler(fnc pgconn.NotificationHandler) BuildConnOptions {
	return func(c *Conn) {
		c.ChannelHandler = fnc
	}
}

// NoticeHandler set same custom method on ApiRoute
func NoticeHandler(fnc pgconn.NoticeHandler) BuildConnOptions {
	return func(c *Conn) {
		c.NoticeHandler = fnc
	}
}

// Channels sets the channels to LISTEN: each gets a goroutine with its own
// connection (not one of the pool) that passes every NOTIFY to ChannelHandler
// and reconnects after errors, see IsReconnectMarker
func Channels(channels ...string) BuildConnOptions {
	return func(c *Conn) {
		c.channels = channels
	}
}

// Conn implement connection to DB over pgx
type Conn struct {
	*pgxpool.Pool
	*pgxpool.Config
	AfterConnect   FncConn
	BeforeAcquire  FncAcqu
	ChannelHandler pgconn.NotificationHandler
	NoticeHandler  pgconn.NoticeHandler
	NoticeMap      map[uint32]*pgconn.Notice
	channels       []string
	ctxPool        context.Context
	lastComTag     pgconn.CommandTag
	Cancel         context.CancelFunc
	lock           sync.RWMutex
}

// NewConn create new instance
func NewConn(afterConnect FncConn, beforeAcquire FncAcqu, noticeHandler pgconn.NoticeHandler, channels ...string) *Conn {
	return &Conn{
		AfterConnect:  afterConnect,
		BeforeAcquire: beforeAcquire,
		NoticeHandler: noticeHandler,
		NoticeMap:     make(map[uint32]*pgconn.Notice, 0),
		channels:      channels,
	}
}

// NewConnWithOptions create new instance
func NewConnWithOptions(options ...BuildConnOptions) *Conn {
	c := &Conn{
		NoticeMap: make(map[uint32]*pgconn.Notice, 0),
	}
	for _, opt := range options {
		opt(c)
	}
	return c
}

// InitConn create pool of connection
func (c *Conn) InitConn(ctx context.Context, dbURL string) error {
	poolCfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		return errors.Wrap(err, "cannot parse config")
	}

	// schema := os.Getenv("PGX_DB_SCHEMA")
	// if schema > "" {
	// 	poolCfg.
	// }
	maxConns := os.Getenv("PGX_MAX_CONNS")
	if maxConns > "" {
		i, err := strconv.Atoi(maxConns)
		if err != nil {
			logs.ErrorLog(err, maxConns)
		} else {
			poolCfg.MaxConns = int32(i)
		}
	}

	poolCfg.ConnConfig.Tracer = &tracelog.TraceLog{
		Logger:   &pgxLog{c},
		LogLevel: SetLogLevel(os.Getenv("PGX_LOG")),
		Config:   nil,
	}

	poolCfg.AfterConnect = c.AfterConnect
	poolCfg.BeforeAcquire = c.BeforeAcquire
	poolCfg.ConnConfig.OnNotice = func(conn *pgconn.PgConn, notice *pgconn.Notice) {
		c.addNotice(conn.PID(), notice)
		if c.NoticeHandler != nil {
			c.NoticeHandler(conn, notice)
		}
	}
	// clear notice
	poolCfg.AfterRelease = func(conn *pgx.Conn) bool {
		c.lock.Lock()
		delete(c.NoticeMap, conn.PgConn().PID())
		c.lock.Unlock()

		return true
	}

	c.Pool, err = pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return errors.Wrap(err, "unable to create database pool")
	}

	if err := c.Ping(ctx); err != nil {
		c.Close()
		return errors.Wrap(err, "unable to ping database")
	}

	c.ctxPool, c.Cancel = context.WithCancel(ctx)

	c.StartChannels()

	return nil
}

func (c *Conn) addNotice(pid uint32, notice *pgconn.Notice) {
	c.lock.Lock()
	c.NoticeMap[pid] = notice
	c.lock.Unlock()
}

// LastRowAffected return number of insert/deleted/updated rows
func (c *Conn) LastRowAffected() int64 {
	return c.lastComTag.RowsAffected()
}

// LastComTag return result of last operation
func (c *Conn) LastComTag() string {
	return c.lastComTag.String()
}

// GetSchema read DB schema & store it
func (c *Conn) GetSchema(ctx context.Context, cfg *dbEngine.CfgDB) (map[string]*string, map[string]dbEngine.Table, map[string]dbEngine.Routine, map[string]dbEngine.Types, error) {
	dbTypes := make(map[string]dbEngine.Types)
	typeBuf := &dbEngine.Types{}
	err := c.SelectAndScanEach(ctx,
		func() error {
			for i, attr := range typeBuf.Attr {
				attr.Column = &Column{
					name:       attr.Name,
					DataType:   attr.Type,
					isNullable: !attr.IsNotNull,
					UdtName:    attr.Type,
				}
				typeBuf.Attr[i] = attr
			}
			dbTypes[typeBuf.Name] = *typeBuf
			*typeBuf = dbEngine.Types{}
			return nil
		},
		typeBuf,
		sqlTypesList)
	if err != nil {
		logs.ErrorLog(err, "during getting databases dbTypes")
	}

	tables, err := c.GetTablesProp(ctx, dbTypes, cfg)
	if err != nil {
		return nil, nil, nil, nil, errors.Wrap(err, "GetTablesProp")
	}

	routines, err := c.GetRoutines(ctx, dbTypes, tables, cfg)
	if err != nil {
		return nil, nil, nil, nil, errors.Wrap(err, "GetRoutines")
	}

	database := make(map[string]*string)

	err = c.SelectOneAndScan(ctx, database, sqlDBSetting)
	if err != nil {
		logs.ErrorLog(err, "during getting settings")
	}

	return database, tables, routines, dbTypes, err
}

// GetTablesProp populate tables schemas data
func (c *Conn) GetTablesProp(ctx context.Context, dbTypes map[string]dbEngine.Types, cfg *dbEngine.CfgDB) (map[string]dbEngine.Table, error) {
	// buf for scan table fields from query
	table := &Table{
		conn: c,
	}

	tables := make(map[string]dbEngine.Table, 0)

	sql := sqlTableList
	if len(cfg.Excluded) > 0 {
		sql = "SELECT * from (" + sql + `) t WHERE table_name !~ '(`
		for i, name := range cfg.Excluded {
			sql += fmt.Sprintf(`%s)`, name)
			if i < len(cfg.Excluded)-1 {
				sql += "|("
			}
		}
		sql += `'`
	}

	// first collect list of tables & release connection,
	// otherwise every nested query acquires a second connection from pool while first is held
	// (with small MaxConns & parallel calls it exhausts/deadlocks the pool)
	list := make([]*Table, 0)
	err := c.SelectAndScanEach(
		ctx,
		func() error {
			list = append(list, &Table{
				conn:    c,
				name:    table.Name(),
				Type:    table.Type,
				comment: table.comment,
			})

			return nil
		},
		table, sql)
	if err != nil {
		return nil, err
	}

	for _, t := range list {
		err := t.GetColumns(ctx, dbTypes)
		if err != nil {
			return nil, errors.Wrapf(err, "during get columns of table '%s'", t.Name())
		}

		err = t.GetIndexes(ctx)
		if err != nil {
			return nil, errors.Wrapf(err, "during get indexes of table '%s'", t.Name())
		}

		tables[t.Name()] = t
	}

	for _, table := range tables {
		for _, col := range table.(*Table).columns {
			if col.DataType == "USER-DEFINED" {

				udtName := strings.TrimPrefix(col.UdtName, "_")
				if t, ok := dbTypes[udtName]; ok {
					col.UserDefined = &t
					//	todo: research how to determinate CITEXT on database
				} else if col.BasicType() == types.UntypedNil {
					if _, ok := tables[udtName]; ok {
						col.basicKind = typesExt.TStruct
					}
					if _, ok := dbTypes[udtName]; ok {
						col.basicKind = typesExt.TStruct
					}
					logs.StatusLog(col.basicKind)
				} else if udtName != "citext" {
					logs.ErrorLog(dbEngine.ErrNotFoundType{
						Name: udtName,
						Type: col.DataType,
					})
				}
			}
			for _, key := range col.Constraints {
				if key != nil && key.ForeignCol == nil {
					if p, ok := tables[key.Parent]; ok {
						key.ForeignCol = p.FindColumn(key.Column)
					}
				}
			}
		}
	}

	return tables, nil
}

// GetRoutines get properties of DB routines & returns them as map
func (c *Conn) GetRoutines(ctx context.Context, dbTypes map[string]dbEngine.Types, tables map[string]dbEngine.Table, cfg *dbEngine.CfgDB) (routines map[string]dbEngine.Routine, err error) {

	routines = make(map[string]dbEngine.Routine, 0)

	sql := sqlRoutineList
	if len(cfg.Excluded) > 0 {
		sql = "SELECT * from (" + sql + `) t WHERE routine_name !~ '(`
		for i, name := range cfg.Excluded {
			sql += fmt.Sprintf(`%s)`, name)
			if i < len(cfg.Excluded)-1 {
				sql += "|("
			}
		}
		sql += `'`
	}

	// routines whose params must be read after the main query is finished (see GetTablesProp)
	list := make([]*Routine, 0)
	err = c.selectAndRunEach(ctx,
		func(values []any, columns []dbEngine.Column) error {

			// use only func knows types
			rType := values[2]
			if rType == nil {
				// not use
				return nil
			}

			rowType, ok := rType.(string)
			if !ok {
				logs.ErrorLog(errors.Wrapf(ErrUnknownRoutineType, " %+v", values))
				return nil
			}

			row := &Routine{
				conn:  c,
				name:  values[1].(string),
				sName: values[0].(string),
				Type:  rowType,
			}
			row.DataType, ok = values[3].(string)
			if !ok && row.Type == "FUNCTION" {
				logs.ErrorLog(errors.Wrapf(ErrFunctionWithoutResultType, " %+v", values))
				return nil
			}

			row.UdtName, ok = values[4].(string)
			if !ok && row.Type == "FUNCTION" {
				logs.ErrorLog(errors.Wrapf(ErrUnknownRoutineType, " %+v", values))
				return nil
			}

			row.Comment, _ = values[5].(string)
			name := values[1].(string)

			fnc, ok := routines[name].(*Routine)
			if ok {
				for fnc.overlay != nil {
					fnc = fnc.overlay
				}
				fnc.overlay = row

			} else {
				routines[name] = row
			}

			list = append(list, row)

			return nil
		}, sql)
	if err != nil {
		return nil, err
	}

	for _, row := range list {
		if err := row.GetParams(ctx, dbTypes, tables); err != nil {
			return nil, errors.Wrapf(err, "during get params of routine '%s'", row.sName)
		}
	}

	return routines, nil
}

// NewTable create new empty Table with name & type
func (c *Conn) NewTable(name, typ string) dbEngine.Table {
	return &Table{conn: c, name: name, Type: typ}
}

// NewTableWithCheck create new Table with name, check the table from schema, populate columns and indexes
func (c *Conn) NewTableWithCheck(ctx context.Context, name string) (*Table, error) {
	table := &Table{
		conn: c,
	}

	isFound := false

	err := c.SelectAndScanEach(
		ctx,
		func() error {
			isFound = true
			return nil
		},
		table, sqlGetTable, name)
	if err != nil {
		return nil, err
	}

	if !isFound {
		return nil, dbEngine.ErrNotFoundTable{Table: name}
	}

	err = table.GetColumns(ctx, nil)
	if err != nil {
		return nil, errors.Wrap(err, "during get columns")
	}

	err = table.GetIndexes(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "during get indexes")
	}

	return table, nil
}

// rowsHandler receives an open result set; the caller of withRows closes rows,
// checks rows.Err() and releases the connection.
type rowsHandler func(conn *pgxpool.Conn, rows pgx.Rows) error

// withRows is the single place where a pool connection is acquired and a query is run.
// It guarantees: conn is released, rows are closed, rows.Err() is checked,
// and an error returned by fn (or by pgx) is never lost.
// acquireTimeout == 0 means "no extra timeout for Acquire".
func (c *Conn) withRows(ctx context.Context, acquireTimeout time.Duration, sql string, args []any, fn rowsHandler) error {
	acqCtx := ctx
	if acquireTimeout > 0 {
		var cancel context.CancelFunc
		acqCtx, cancel = context.WithTimeout(ctx, acquireTimeout)
		defer cancel()
	}

	conn, err := c.Acquire(acqCtx)
	if err != nil {
		// the state of the pool tells why: all connections busy (Acquired = max) -
		// a leak or too small a pool (PGX_MAX_CONNS); none busy - the database
		// does not answer
		return errors.Wrapf(err, "c.Acquire (%s) for %s", c.GetStat(), sql)
	}

	defer conn.Release()

	rows, err := conn.Query(ctx, sql, args...)
	if err != nil {
		logs.DebugLog(c.addNoticeToErrLog(conn, sql, args)...)
		return err
	}
	// safety net: Close is idempotent
	defer rows.Close()

	err = fn(conn, rows)
	if err == nil {
		// Close drains the result & finalizes it; only after that rows.Err() is reliable
		rows.Close()
		err = rows.Err()
	}

	if err != nil {
		logs.DebugLog(c.addNoticeToErrLog(conn, sql, args)...)
		return err
	}

	return nil
}

// SelectAndPerformRaw  run sql with args & run each every row
// NOTE: raw values are valid only during each call - pgx reuses the buffer on next row.
func (c *Conn) SelectAndPerformRaw(ctx context.Context, each dbEngine.FncRawRow, sql string, args ...any) error {
	return c.withRows(ctx, 0, sql, args, func(conn *pgxpool.Conn, rows pgx.Rows) error {
		if each == nil {
			return nil
		}

		var columns []dbEngine.Column
		for rows.Next() {
			if columns == nil {
				columns = c.getColumns(rows, conn)
			}
			if err := each(rows.RawValues(), columns); err != nil {
				return err
			}
		}

		return nil
	})
}

// SelectAndScanEach run sql with args return every row into rowValues & run each
func (c *Conn) SelectAndScanEach(ctx context.Context, each func() error, rowValue dbEngine.RowScanner,
	sql string, args ...any) error {

	return c.withRows(ctx, 0, sql, args, func(conn *pgxpool.Conn, rows pgx.Rows) error {
		var columns []dbEngine.Column
		for rows.Next() {
			if columns == nil {
				columns = c.getColumns(rows, conn)
			}

			// GetFields is called per row on purpose: Table/Routine create a new buffer each time
			if err := rows.Scan(rowValue.GetFields(columns)...); err != nil {
				return errors.Wrap(err, "rows.Scan")
			}

			if each != nil {
				if err := each(); err != nil {
					return err
				}
			}
		}

		return nil
	})
}

// SelectOneAndScan run sql with args return rows into rowValues
func (c *Conn) SelectOneAndScan(ctx context.Context, rowValues any, sql string, args ...any) error {
	if rowValues == nil {
		return dbEngine.ErrWrongType{
			Name:     "rowValues",
			TypeName: fmt.Sprintf("%T", rowValues),
			Attr:     "nil",
		}
	}

	return c.withRows(ctx, 5*time.Second, sql, args, func(conn *pgxpool.Conn, rows pgx.Rows) error {
		if !rows.Next() {
			// distinguish "no rows" from a query error
			if err := rows.Err(); err != nil {
				return err
			}
			return pgx.ErrNoRows
		}

		columns := c.getColumns(rows, conn)
		dest, afterScan := c.getFieldForScan(rowValues, columns)
		if dest == nil {
			dest = []any{rowValues}
		}

		if err := rows.Scan(dest...); err != nil {
			return errors.Wrap(err, "rows.Scan")
		}
		if afterScan != nil {
			afterScan()
		}

		// finish the result before reading notices - they may arrive with the tail of the result
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		if n, ok := c.GetNotice(conn); ok && n.Code > "00000" && n.Code != "42P07" {
			return (*pgconn.PgError)(n)
		}

		return nil
	})
}

// CopyCSV is CopyFromCSV for a fasthttp request handler.
func (c *Conn) CopyCSV(ctx *fasthttp.RequestCtx, csv *csv.CsvReader) (string, error) {
	return c.CopyFromCSV(ctx, csv)
}

// CopyFromCSV streams csv into its table with COPY ... FROM STDIN and returns the command tag.
// Rows that fail to convert are skipped (ON_ERROR 'ignore'), so PostgreSQL 17 or newer is required.
func (c *Conn) CopyFromCSV(ctx context.Context, csv *csv.CsvReader) (string, error) {
	conn, err := c.Acquire(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Release()
	b := &dbEngine.SQLBuilder{}

	if err := dbEngine.ColumnsForSelect(csv.Columns...)(b); err != nil {
		return "", err
	}

	sql := fmt.Sprintf(
		`COPY %s (%s) FROM STDIN WITH (FORMAT csv, DELIMITER '%c', QUOTE '"', NULL '', ENCODING 'UTF8', ON_ERROR 'ignore', LOG_VERBOSITY 'verbose')`,
		csv.Table.Name(),
		b.Select(),
		csv.Comma,
	)
	logs.StatusLog(sql)
	ct, err := conn.Conn().PgConn().CopyFrom(ctx, csv, sql)
	if err != nil {
		return "", err
	}
	c.lastComTag = ct

	return ct.String(), nil
}

// mapForScan scans into temp buffer and copies values into map after Scan
// (map values aren't addressable, so we can't pass &r[name] to Scan)
func mapForScan[T any](r map[string]T, columns []dbEngine.Column) ([]any, func()) {
	buf := make([]T, len(columns))
	dest := make([]any, len(columns))
	for i := range buf {
		dest[i] = &buf[i]
	}

	return dest, func() {
		for i, col := range columns {
			r[col.Name()] = buf[i]
		}
	}
}

func mapPointersForScan[T any](r map[string]*T, columns []dbEngine.Column) []any {
	v := make([]any, len(columns))
	for i, col := range columns {
		p, ok := r[col.Name()]
		if !ok || p == nil {
			p = new(T)
			r[col.Name()] = p
		}
		v[i] = p
	}

	return v
}

// getFieldForScan returns destinations for rows.Scan and optional func, which must be called after successful Scan
func (c *Conn) getFieldForScan(rowValues any, columns []dbEngine.Column) ([]any, func()) {
	switch r := rowValues.(type) {
	case []any:
		return r, nil

	case dbEngine.RowScanner:
		return r.GetFields(columns), nil

	case map[string]*string:
		return mapPointersForScan(r, columns), nil

	case map[string]string:
		return mapForScan(r, columns)

	case map[string]int:
		return mapForScan(r, columns)

	case map[string]int32:
		return mapForScan(r, columns)

	case map[string]int64:
		return mapForScan(r, columns)

	case map[string]float32:
		return mapForScan(r, columns)

	case map[string]float64:
		return mapForScan(r, columns)

	case map[string]any:
		return mapForScan(r, columns)

	case []string:
		return sliceForScan(r), nil

	case []int:
		return sliceForScan(r), nil

	case []int8:
		return sliceForScan(r), nil

	case []int16:
		return sliceForScan(r), nil

	case []int32:
		return sliceForScan(r), nil

	case []int64:
		return sliceForScan(r), nil

	case []float32:
		return sliceForScan(r), nil

	case []float64:
		return sliceForScan(r), nil

	case []time.Time:
		return sliceForScan(r), nil

	case []*time.Time:
		return sliceForScan(r), nil

	default:
		return nil, nil
	}
}

func sliceForScan[T any](arr []T) []any {
	v := make([]any, len(arr))
	for i := range arr {
		v[i] = &(arr[i])
	}

	return v
}

// SelectToMap run sql with args return rows as map[{name_column}]
// case of executed - gets one record (first); returns empty map if there are no rows
func (c *Conn) SelectToMap(ctx context.Context, sql string, args ...any) (map[string]any, error) {
	var res map[string]any
	err := c.withRows(ctx, 0, sql, args, func(_ *pgxpool.Conn, rows pgx.Rows) (err error) {
		res, err = pgx.CollectOneRow(rows, pgx.RowToMap)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return make(map[string]any), nil
	}
	if err != nil {
		return nil, errors.Wrap(err, "SelectToMap")
	}

	return res, nil
}

// SelectToMaps run sql with args return rows as slice of map[{name_column}]
func (c *Conn) SelectToMaps(ctx context.Context, sql string, args ...any) ([]map[string]any, error) {
	var maps []map[string]any
	err := c.withRows(ctx, 0, sql, args, func(_ *pgxpool.Conn, rows pgx.Rows) (err error) {
		maps, err = pgx.CollectRows(rows, pgx.RowToMap)
		return err
	})
	if err != nil {
		return nil, errors.Wrap(err, "SelectToMaps")
	}

	return maps, nil
}

// SelectToMultiDimension run sql with args and return rows (slice of record) and columns
func (c *Conn) SelectToMultiDimension(ctx context.Context, sql string, args ...any) (
	rows [][]any, cols []dbEngine.Column, err error) {

	err = c.withRows(ctx, 0, sql, args, func(conn *pgxpool.Conn, r pgx.Rows) (err error) {
		cols = c.getColumns(r, conn)
		rows, err = pgx.CollectRows(r, func(row pgx.CollectableRow) ([]any, error) {
			return row.Values()
		})
		return err
	})
	if err != nil {
		return nil, nil, err
	}

	return rows, cols, nil
}

// SelectAndRunEach run sql with args and performs each every row of query results
func (c *Conn) SelectAndRunEach(ctx context.Context, each dbEngine.FncEachRow, sql string, args ...any) error {

	return c.selectAndRunEach(ctx, each, sql, args...)
}

func (c *Conn) selectAndRunEach(ctx context.Context, each dbEngine.FncEachRow,
	sql string, args ...any) error {

	return c.withRows(ctx, 0, sql, args, func(conn *pgxpool.Conn, rows pgx.Rows) error {
		var columns []dbEngine.Column
		for rows.Next() {
			// rows.Values() returns a new slice every row - safe to keep it in each
			values, err := rows.Values()
			if err != nil {
				return errors.Wrap(err, "rows.Values")
			}

			if each == nil {
				continue
			}

			if columns == nil {
				columns = c.getColumns(rows, conn)
			}

			if err := each(values, columns); err != nil {
				return err
			}
		}

		return nil
	})
}

func (c *Conn) getColumns(rows pgx.Rows, conn *pgxpool.Conn) []dbEngine.Column {
	fields := rows.FieldDescriptions()
	columns := make([]dbEngine.Column, len(fields))
	for i, col := range fields {
		dType, ok := conn.Conn().TypeMap().TypeForOID(col.DataTypeOID)
		if ok {
			columns[i] = &Column{name: col.Name, DataType: dType.Name, UdtName: dType.Name}
		} else {
			columns[i] = &Column{name: col.Name}
		}
		// logs.StatusLog(fields)
	}

	return columns
}

// GetStat return stats of Pool
func (c *Conn) GetStat() string {
	s := c.Pool.Stat()
	return fmt.Sprintf("Acquired: %d/%d %v idle: %d, total: %d, max: %d",
		s.AcquiredConns(),
		s.AcquireCount(),
		s.AcquireDuration(),
		s.IdleConns(),
		s.TotalConns(),
		s.MaxConns(),
	)
}

// ExecDDL execute sql
func (c *Conn) ExecDDL(ctx context.Context, sql string, args ...any) error {
	comTag, err := c.Exec(ctx, sql, args...)
	// if err != nil {
	// 	logs.DebugLog("%v '%s' %s", comTag., err, strings.Split(sqlTypesList, "\n")[0])
	// }

	c.lastComTag = comTag

	return err
}

// StartChannels starts listeners of PSQL channels according to list of channels
func (c *Conn) StartChannels() {
	for _, ch := range c.channels {
		go c.listen(ch)
	}
}

// GetNotice return last notice of conn
func (c *Conn) GetNotice(conn *pgxpool.Conn) (n *pgconn.Notice, ok bool) {
	c.lock.RLock()
	defer c.lock.RUnlock()
	n, ok = c.NoticeMap[conn.Conn().PgConn().PID()]

	return
}

// listenRetryMax caps the pause between attempts to reconnect a listener.
const listenRetryMax = 30 * time.Second

// listen receives the NOTIFY messages of channel ch until the context of the
// pool ends. It runs on its own connection, not one of the pool, so a listener
// never takes a connection from the queries. A broken connection is reopened
// with a growing pause; NOTIFY sent while it was down are lost, so after every
// reconnect ChannelHandler gets a marker: a Notification of channel ch with
// PID 0 and an empty Payload (see IsReconnectMarker) - e.g. to drop caches.
func (c *Conn) listen(ch string) {
	delay := time.Second
	for attempt := 0; c.ctxPool.Err() == nil; attempt++ {
		start := time.Now()
		err := c.listenOnce(ch, attempt > 0)
		if c.ctxPool.Err() != nil {
			return
		}
		if time.Since(start) > time.Minute {
			delay = time.Second // the connection worked: start the pauses again
		}

		logs.ErrorLog(err, "listen channel %s: reconnect in %v", ch, delay)
		select {
		case <-c.ctxPool.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, listenRetryMax)
	}
}

// listenOnce opens a connection, runs LISTEN ch and passes every notification
// to the handler until an error; reconnected sends the marker first.
func (c *Conn) listenOnce(ch string, reconnected bool) error {
	cfg := c.Pool.Config().ConnConfig
	cfg.OnNotice = func(conn *pgconn.PgConn, notice *pgconn.Notice) {
		if c.NoticeHandler != nil {
			c.NoticeHandler(conn, notice)
		}
	}

	conn, err := pgx.ConnectConfig(c.ctxPool, cfg)
	if err != nil {
		return errors.Wrap(err, "connect")
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Close(ctx)
	}()

	cTag, err := conn.Exec(c.ctxPool, "listen "+pgx.Identifier{ch}.Sanitize())
	if err != nil {
		return errors.Wrap(err, "cannot open listen channel")
	}
	logs.StatusLog("%s chan %s", cTag, ch)

	if reconnected {
		c.notify(conn.PgConn(), &pgconn.Notification{Channel: ch})
	}

	for {
		n, err := conn.WaitForNotification(c.ctxPool)
		if err != nil {
			return errors.Wrap(err, "waiting for notification")
		}
		c.notify(conn.PgConn(), n)
	}
}

// notify passes n to ChannelHandler; a panic of the handler is logged and
// does not stop the listener.
func (c *Conn) notify(conn *pgconn.PgConn, n *pgconn.Notification) {
	defer func() {
		if r := recover(); r != nil {
			logs.ErrorLog(fmt.Errorf("panic in ChannelHandler: %v", r), n.Channel, n.Payload)
		}
	}()

	if c.ChannelHandler != nil {
		c.ChannelHandler(conn, n)
		return
	}
	logs.DebugLog("PID: %d, Channel: %s, Payload: %s", n.PID, n.Channel, n.Payload)
}

// IsReconnectMarker reports whether n is the marker that listen sends after
// reconnecting: notifications of the channel may have been lost meanwhile.
func IsReconnectMarker(n *pgconn.Notification) bool {
	return n != nil && n.PID == 0 && n.Payload == ""
}

func (c *Conn) addNoticeToErrLog(conn *pgxpool.Conn, args ...any) []any {
	n, ok := c.GetNotice(conn)
	if ok {
		return append(args, n)
	}

	return args
}
