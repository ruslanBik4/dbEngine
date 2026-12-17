// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package proto

import (
	"bytes"
	"strings"
	"text/template"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

var funcs = template.FuncMap{
	"title": func(s string) string { return strings.ToUpper(s[:1]) + s[1:] },
}

func render(text string, data any) string {
	var b bytes.Buffer
	if err := template.Must(template.New("").Funcs(funcs).Parse(text)).Execute(&b, data); err != nil {
		panic(err) // the templates are constants: a failure is a bug
	}

	return b.String()
}

func (m *model) render(text string) string { return render(text, m) }

// IsPostgres and the others select the parts of the runtime for the database.
func (m *model) IsPostgres() bool { return m.Driver == schema.Postgres }
func (m *model) IsMySQL() bool    { return m.Driver == schema.MySQL }
func (m *model) IsSQLite() bool   { return m.Driver == schema.SQLite }
func (m *model) IsOracle() bool   { return m.Driver == schema.Oracle }
func (m *model) IsGRPC() bool     { return m.Transport == GRPC }

// SQLDriverName is the database/sql driver name.
func (m *model) SQLDriverName() string { n, _ := m.sqlDriver(); return n }

// DriverModule is the module of the database/sql driver.
func (m *model) DriverModule() string {
	_, imp := m.sqlDriver()
	return strings.TrimSuffix(imp, "/stdlib")
}

func (m *model) goRuntime() string { return m.render(tplRuntime) }

const tplRuntime = goHeader + `package server

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"time"
{{if .IsGRPC}}
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"{{else}}
	"connectrpc.com/connect"{{end}}
{{- if .Arrays}}
	"github.com/jackc/pgx/v5/pgtype"{{end}}
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// table describes a table for the generic operations.
type table struct {
	name          string // quoted
	columns       []column
	selectSQL     string // all columns, no WHERE
	order         string // " ORDER BY <primary key>" or ""
	findSQL       string // selectSQL by the primary key
	key           []int  // columns of the primary key, in the order of the parameters
	deleteSQL     string
	byConflictSQL string
	conflict      []int // columns an upsert matches rows on
	auto          int   // generated key column, -1 if none
}

type column struct {
	field      string // protobuf field name
	ident      string // quoted column name
	value      string // parameter expression, %s is the placeholder
	primary    bool
	auto       bool
	hasDefault bool
}

type rowScanner interface{ Scan(dest ...any) error }

// param returns the placeholder number n (from 1).
func param(n int) string {
{{- if .IsPostgres}}
	return "$" + strconv.Itoa(n)
{{- else if .IsOracle}}
	return ":" + strconv.Itoa(n)
{{- else}}
	_ = n
	return "?"
{{- end}}
}

// page limits a query to a page.
func page(query string, limit, offset int) string {
{{- if .IsOracle}}
	return fmt.Sprintf("%s OFFSET %d ROWS FETCH NEXT %d ROWS ONLY", query, offset, limit)
{{- else}}
	return fmt.Sprintf("%s LIMIT %d OFFSET %d", query, limit, offset)
{{- end}}
}

func (t *table) keyOf(vals []any) []any {
	key := make([]any, len(t.key))
	for i, c := range t.key {
		key[i] = vals[c]
	}

	return key
}

func (t *table) conflictOf(vals []any) []any {
	res := make([]any, len(t.conflict))
	for i, c := range t.conflict {
		res[i] = vals[c]
	}

	return res
}

// insert writes a row: columns with a default are left out when their field is
// unset, and so is the generated key. It returns the primary key of the row,
// with the values the database made for the key columns it filled.
func (t *table) insert(ctx context.Context, db *sql.DB, vals []any, set []bool) ([]any, error) {
	var names, places []string
	var args []any
	for i, c := range t.columns {
		if (c.auto || c.hasDefault) && !set[i] {
			continue
		}
		args = append(args, vals[i])
		names = append(names, c.ident)
		places = append(places, fmt.Sprintf(c.value, param(len(args))))
	}

	query := "INSERT INTO " + t.name
	switch {
	case len(names) > 0:
		query += " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(places, ", ") + ")"
{{- if .IsMySQL}}
	default:
		query += " () VALUES ()"
{{- else if .IsOracle}}
	case t.auto >= 0:
		query += " (" + t.columns[t.auto].ident + ") VALUES (DEFAULT)"
	default:
		return nil, newError(codeInvalidArgument, "no column to insert")
{{- else}}
	default:
		query += " DEFAULT VALUES"
{{- end}}
	}

	key := t.keyOf(vals)
	missing := false // a key column left to the database
	for _, c := range t.key {
		missing = missing || !set[c]
	}
	if !missing {
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			return nil, dbError(err)
		}
		return key, nil
	}
{{- if or .IsPostgres .IsSQLite}}

	idents := make([]string, len(t.key))
	dest := make([]any, len(t.key))
	for i, c := range t.key {
		idents[i] = t.columns[c].ident
		dest[i] = &key[i]
	}
	if err := db.QueryRowContext(ctx, query+" RETURNING "+strings.Join(idents, ", "), args...).Scan(dest...); err != nil {
		return nil, dbError(err)
	}
{{- else}}
	for _, c := range t.key {
		if !set[c] && c != t.auto {
			return nil, newError(codeInvalidArgument, "%s is required", t.columns[c].field)
		}
	}

	var id int64
{{- if .IsMySQL}}
	res, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, dbError(err)
	}
	if id, err = res.LastInsertId(); err != nil {
		return nil, dbError(err)
	}
{{- else}}
	query += " RETURNING " + t.columns[t.auto].ident + " INTO " + param(len(args)+1)
	args = append(args, sql.Out{Dest: &id})
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		return nil, dbError(err)
	}
{{- end}}
	for i, c := range t.key {
		if c == t.auto {
			key[i] = id
		}
	}
{{- end}}

	return key, nil
}

// maskColumns returns the columns of the field mask paths; all non-key columns when paths is empty.
func (t *table) maskColumns(paths []string) ([]int, error) {
	var res []int
	if len(paths) == 0 {
		for i, c := range t.columns {
			if !c.primary {
				res = append(res, i)
			}
		}
		return res, nil
	}

	seen := map[int]bool{}
	for _, path := range paths {
		i := t.column(path)
		switch {
		case i < 0:
			return nil, newError(codeInvalidArgument, "update_mask: unknown field %q", path)
		case t.columns[i].primary:
			return nil, newError(codeInvalidArgument, "update_mask: %q is part of the primary key", path)
		case !seen[i]:
			seen[i] = true
			res = append(res, i)
		}
	}

	return res, nil
}

func (t *table) column(field string) int {
	for i, c := range t.columns {
		if c.field == field {
			return i
		}
	}

	return -1
}

// update sets the columns cols of the row with the primary key in vals.
func (t *table) update(ctx context.Context, db *sql.DB, vals []any, set []bool, cols []int) error {
	for _, c := range t.key {
		if !set[c] {
			return newError(codeInvalidArgument, "%s is required", t.columns[c].field)
		}
	}

	var sets, conds []string
	var args []any
	for _, i := range cols {
		args = append(args, vals[i])
		sets = append(sets, t.columns[i].ident+" = "+fmt.Sprintf(t.columns[i].value, param(len(args))))
	}
	for _, i := range t.key {
		args = append(args, vals[i])
		conds = append(conds, t.columns[i].ident+" = "+fmt.Sprintf(t.columns[i].value, param(len(args))))
	}
	query := "UPDATE " + t.name + " SET " + strings.Join(sets, ", ") + " WHERE " + strings.Join(conds, " AND ")
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		return dbError(err)
	}

	return nil
}

// upsert inserts the row or updates the one with the same conflict columns.
// Like insert it leaves out unset fields of columns with a default.
func (t *table) upsert(ctx context.Context, db *sql.DB, vals []any, set []bool) error {
	var cols, update []int
	for i, c := range t.columns {
		if c.auto || (c.hasDefault && !set[i]) {
			continue
		}
		cols = append(cols, i)
		if !contains(t.conflict, i) {
			update = append(update, i)
		}
	}
	if len(cols) == 0 {
		return newError(codeInvalidArgument, "no column to write")
	}

	names := make([]string, len(cols))
	places := make([]string, len(cols))
	args := make([]any, len(cols))
	for j, i := range cols {
		names[j] = t.columns[i].ident
		args[j] = vals[i]
		places[j] = fmt.Sprintf(t.columns[i].value, param(j+1))
	}
{{- if .IsOracle}}
	src := make([]string, len(cols))
	ins := make([]string, len(cols))
	for j := range cols {
		src[j] = places[j] + " AS " + names[j]
		ins[j] = "s." + names[j]
	}
	on := make([]string, len(t.conflict))
	for j, i := range t.conflict {
		on[j] = "t." + t.columns[i].ident + " = s." + t.columns[i].ident
	}
	query := "MERGE INTO " + t.name + " t USING (SELECT " + strings.Join(src, ", ") + " FROM dual) s ON (" +
		strings.Join(on, " AND ") + ")"
	if len(update) > 0 {
		sets := make([]string, len(update))
		for j, i := range update {
			sets[j] = "t." + t.columns[i].ident + " = s." + t.columns[i].ident
		}
		query += " WHEN MATCHED THEN UPDATE SET " + strings.Join(sets, ", ")
	}
	query += " WHEN NOT MATCHED THEN INSERT (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(ins, ", ") + ")"
{{- else}}
	query := "INSERT INTO " + t.name + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(places, ", ") + ")"
	sets := make([]string, len(update))
{{- if .IsMySQL}}
	for j, i := range update {
		sets[j] = t.columns[i].ident + " = VALUES(" + t.columns[i].ident + ")"
	}
	if len(sets) == 0 {
		first := t.columns[t.conflict[0]].ident
		sets = []string{first + " = " + first}
	}
	query += " ON DUPLICATE KEY UPDATE " + strings.Join(sets, ", ")
{{- else}}
	conflict := make([]string, len(t.conflict))
	for j, i := range t.conflict {
		conflict[j] = t.columns[i].ident
	}
	query += " ON CONFLICT (" + strings.Join(conflict, ", ") + ")"
	for j, i := range update {
		sets[j] = t.columns[i].ident + " = EXCLUDED." + t.columns[i].ident
	}
	if len(sets) == 0 {
		query += " DO NOTHING"
	} else {
		query += " DO UPDATE SET " + strings.Join(sets, ", ")
	}
{{- end}}
{{- end}}

	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		return dbError(err)
	}

	return nil
}

func contains(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}

	return false
}

// delete removes the row with the key; NotFound when there is none.
func (t *table) delete(ctx context.Context, db *sql.DB, key []any) error {
	res, err := db.ExecContext(ctx, t.deleteSQL, key...)
	if err != nil {
		return dbError(err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return newError(codeNotFound, "row not found")
	}

	return nil
}

func findRow[T any](ctx context.Context, db *sql.DB, query string, args []any, scan func(rowScanner) (T, error)) (T, error) {
	row, err := scan(db.QueryRowContext(ctx, query, args...))
	if err != nil {
		var zero T
		return zero, dbError(err)
	}

	return row, nil
}

// Page sizes of List.
const (
	DefaultPageSize = 50
	MaxPageSize     = 1000
)

func listRows[T any](ctx context.Context, db *sql.DB, t *table, size int32, token string,
	scan func(rowScanner) (T, error)) ([]T, string, error) {
	offset, err := decodeToken(token)
	if err != nil {
		return nil, "", newError(codeInvalidArgument, "bad page_token")
	}
	switch {
	case size <= 0:
		size = DefaultPageSize
	case size > MaxPageSize:
		size = MaxPageSize
	}

	rows, err := db.QueryContext(ctx, page(t.selectSQL+t.order, int(size)+1, offset))
	if err != nil {
		return nil, "", dbError(err)
	}
	defer rows.Close()

	res := make([]T, 0, size)
	for rows.Next() {
		r, err := scan(rows)
		if err != nil {
			return nil, "", dbError(err)
		}
		res = append(res, r)
	}
	if err := rows.Err(); err != nil {
		return nil, "", dbError(err)
	}

	next := ""
	if len(res) > int(size) {
		res = res[:size]
		next = encodeToken(offset + int(size))
	}

	return res, next, nil
}

// The page token is opaque to clients: an offset today, it may become a key later.
func encodeToken(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("o" + strconv.Itoa(offset)))
}

func decodeToken(token string) (int, error) {
	if token == "" {
		return 0, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(b) < 2 || b[0] != 'o' {
		return 0, errors.New("bad token")
	}
	n, err := strconv.Atoi(string(b[1:]))
	if err != nil || n < 0 {
		return 0, errors.New("bad token")
	}

	return n, nil
}

// codes of errors, the same numbers in gRPC and Connect.
type code uint32

const (
	codeCanceled           code = 1
	codeInvalidArgument    code = 3
	codeDeadlineExceeded   code = 4
	codeNotFound           code = 5
	codeAlreadyExists      code = 6
	codeFailedPrecondition code = 9
	codeInternal           code = 13
)

func newError(c code, format string, args ...any) error {
{{- if .IsGRPC}}
	return status.Errorf(codes.Code(c), format, args...)
{{- else}}
	return connect.NewError(connect.Code(c), fmt.Errorf(format, args...))
{{- end}}
}

func isAPIError(err error) bool {
{{- if .IsGRPC}}
	_, ok := status.FromError(err)
	return ok
{{- else}}
	var ce *connect.Error
	return errors.As(err, &ce)
{{- end}}
}

// dbError turns an error of the database into a status: constraint violations
// become client errors, the rest is logged and answered as Internal.
func dbError(err error) error {
	switch {
	case err == nil:
		return nil
	case isAPIError(err):
		return err
	case errors.Is(err, sql.ErrNoRows):
		return newError(codeNotFound, "row not found")
	case errors.Is(err, context.Canceled):
		return newError(codeCanceled, "canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return newError(codeDeadlineExceeded, "deadline exceeded")
	}

	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case containsAny(low, "duplicate key", "unique constraint", "duplicate entry", "ora-00001"):
		return newError(codeAlreadyExists, "%s", msg)
	case containsAny(low, "foreign key", "ora-02291", "ora-02292"):
		return newError(codeFailedPrecondition, "%s", msg)
	case containsAny(low, "not-null", "not null", "cannot be null", "ora-01400", "check constraint",
		"invalid input", "out of range", "incorrect", "too long", "ora-01722", "ora-01843", "ora-12899"):
		return newError(codeInvalidArgument, "%s", msg)
	}
	log.Printf("database error: %v", err)

	return newError(codeInternal, "database error")
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}

	return false
}

func columnError(name string, err error) error { return fmt.Errorf("column %s: %w", name, err) }
{{- if not .IsGRPC}}

// unary calls a service method for a Connect handler.
func unary[Req, Res any](ctx context.Context, req *connect.Request[Req],
	call func(context.Context, *Req) (*Res, error)) (*connect.Response[Res], error) {
	res, err := call(ctx, req.Msg)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(res), nil
}
{{- end}}
{{- if .Arrays}}

var pgTypes = pgtype.NewMap()

// pgArray scans a PostgreSQL array into the slice dst points to.
func pgArray(dst any) sql.Scanner { return pgTypes.SQLScanner(dst) }
{{- end}}

// ---- values read from the database ----

func required[T any](v any, conv func(any) (T, error)) (T, error) {
	if v == nil {
		var zero T
		return zero, nil
	}

	return conv(v)
}

func optional[T any](v any, conv func(any) (T, error)) (*T, error) {
	if v == nil {
		return nil, nil
	}
	x, err := conv(v)
	if err != nil {
		return nil, err
	}

	return &x, nil
}

func text(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case []byte:
		return string(x), true
	}

	return "", false
}

func toInt64(v any) (int64, error) {
	switch x := v.(type) {
	case int64:
		return x, nil
	case int32:
		return int64(x), nil
	case int:
		return int64(x), nil
	case uint64:
		if x > math.MaxInt64 {
			return 0, fmt.Errorf("%d is out of int64", x)
		}
		return int64(x), nil
	case float64:
		return int64(x), nil
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	}
	s, ok := text(v)
	if !ok {
		s = fmt.Sprint(v)
	}
	if n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
		return n, nil
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || f != math.Trunc(f) {
		return 0, fmt.Errorf("%q is not an integer", s)
	}

	return int64(f), nil
}

func toInt32(v any) (int32, error) {
	n, err := toInt64(v)
	if err == nil && (n < math.MinInt32 || n > math.MaxInt32) {
		err = fmt.Errorf("%d is out of int32", n)
	}

	return int32(n), err
}

func toUint64(v any) (uint64, error) {
	switch x := v.(type) {
	case uint64:
		return x, nil
	case int64:
		if x < 0 {
			return 0, fmt.Errorf("%d is negative", x)
		}
		return uint64(x), nil
	}
	s, ok := text(v)
	if !ok {
		s = fmt.Sprint(v)
	}

	return strconv.ParseUint(strings.TrimSpace(s), 10, 64)
}

func toUint32(v any) (uint32, error) {
	n, err := toUint64(v)
	if err == nil && n > math.MaxUint32 {
		err = fmt.Errorf("%d is out of uint32", n)
	}

	return uint32(n), err
}

func toFloat64(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case float32:
		return float64(x), nil
	case int64:
		return float64(x), nil
	}
	s, ok := text(v)
	if !ok {
		s = fmt.Sprint(v)
	}

	return strconv.ParseFloat(strings.TrimSpace(s), 64)
}

func toFloat32(v any) (float32, error) {
	f, err := toFloat64(v)
	return float32(f), err
}

func toBool(v any) (bool, error) {
	switch x := v.(type) {
	case bool:
		return x, nil
	case int64:
		return x != 0, nil
	case float64:
		return x != 0, nil
	}
	s, ok := text(v)
	if !ok {
		s = fmt.Sprint(v)
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "t", "true", "y", "yes", "on":
		return true, nil
	case "0", "f", "false", "n", "no", "off":
		return false, nil
	}

	return false, fmt.Errorf("%q is not a boolean", s)
}

func toString(v any) (string, error) {
	if s, ok := text(v); ok {
		return s, nil
	}
	switch x := v.(type) {
	case time.Time:
		return x.Format(time.RFC3339Nano), nil
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), nil
	case float32:
		return strconv.FormatFloat(float64(x), 'f', -1, 32), nil
	}

	return fmt.Sprint(v), nil
}

func toBytes(v any) ([]byte, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case []byte:
		return append([]byte{}, x...), nil
	case string:
		return []byte(x), nil
	}

	return nil, fmt.Errorf("%T is not bytes", v)
}

// toDate returns YYYY-MM-DD.
func toDate(v any) (string, error) {
	if t, ok := v.(time.Time); ok {
		return t.Format(time.DateOnly), nil
	}
	s, err := toString(v)
	if len(s) >= 10 {
		if _, perr := time.Parse(time.DateOnly, s[:10]); perr == nil {
			return s[:10], nil
		}
	}

	return s, err
}

// toClock returns HH:MM:SS[.fraction].
func toClock(v any) (string, error) {
	switch x := v.(type) {
	case time.Time:
		return x.Format("15:04:05.999999"), nil
	case time.Duration:
		return clock(x), nil
	case int64: // microseconds
		return clock(time.Duration(x) * time.Microsecond), nil
	}

	return toString(v)
}

func clock(d time.Duration) string {
	t := time.Time{}.Add(d)
	return t.Format("15:04:05.999999")
}

func toUUID(v any) (string, error) {
	switch x := v.(type) {
	case [16]byte:
		return uuidString(x[:]), nil
	case []byte:
		if len(x) == 16 {
			return uuidString(x), nil
		}
	}

	return toString(v)
}

func uuidString(b []byte) string {
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

var timeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999 -0700 MST",
	"2006-01-02 15:04:05.999999999-07",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999",
	time.DateOnly,
}

func toTime(v any) (time.Time, error) {
	if t, ok := v.(time.Time); ok {
		return t, nil
	}
	s, ok := text(v)
	if !ok {
		return time.Time{}, fmt.Errorf("%T is not a time", v)
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("%q is not a time", s)
}

func timestampOf(v any) (*timestamppb.Timestamp, error) {
	if v == nil {
		return nil, nil
	}
	t, err := toTime(v)
	if err != nil {
		return nil, err
	}

	return timestamppb.New(t), nil
}

func jsonOf(v any) (*structpb.Value, error) {
	if v == nil {
		return nil, nil
	}
	b, ok := v.([]byte)
	if s, isText := v.(string); isText {
		b, ok = []byte(s), true
	}
	if !ok { // a driver that decodes JSON itself
		var err error
		if b, err = json.Marshal(v); err != nil {
			return nil, err
		}
	}
	res := &structpb.Value{}
	if err := protojson.Unmarshal(b, res); err != nil {
		return nil, err
	}

	return res, nil
}

func timestamps(ts []time.Time) []*timestamppb.Timestamp {
	if ts == nil {
		return nil
	}
	res := make([]*timestamppb.Timestamp, len(ts))
	for i, t := range ts {
		res[i] = timestamppb.New(t)
	}

	return res
}

func dateStrings(list []string) []string {
	for i, s := range list {
		if len(s) > 10 && s[10] == ' ' { // a driver that adds a time
			list[i] = s[:10]
		}
	}

	return list
}

func jsonValues(list []string) ([]*structpb.Value, error) {
	if list == nil {
		return nil, nil
	}
	res := make([]*structpb.Value, len(list))
	for i, s := range list {
		v, err := jsonOf(s)
		if err != nil {
			return nil, err
		}
		res[i] = v
	}

	return res, nil
}

// ---- values written to the database ----

func optionalArg[T any](p *T) any {
	if p == nil {
		return nil
	}

	return *p
}

func timeArg(t *timestamppb.Timestamp) any {
	if t == nil {
		return nil
	}

	return t.AsTime()
}

func bytesArg(b []byte) any {
	if b == nil {
		return nil
	}

	return b
}

func nonNilBytes(b []byte) []byte {
	if b == nil {
		return []byte{}
	}

	return b
}

func jsonArg(v *structpb.Value) (any, error) {
	if v == nil {
		return nil, nil
	}
	b, err := protojson.Marshal(v)
	if err != nil {
		return nil, err
	}

	return string(b), nil
}

func nonNilSlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}

	return s
}

func timeArgs(ts []*timestamppb.Timestamp) any {
	if ts == nil {
		return nil
	}
	res := make([]time.Time, len(ts))
	for i, t := range ts {
		res[i] = t.AsTime()
	}

	return res
}

func dateArgs(list []string) (any, error) {
	if list == nil {
		return nil, nil
	}
	res := make([]time.Time, len(list))
	for i, s := range list {
		t, err := time.Parse(time.DateOnly, s)
		if err != nil {
			return nil, err
		}
		res[i] = t
	}

	return res, nil
}

func jsonArgs(list []*structpb.Value) (any, error) {
	if list == nil {
		return nil, nil
	}
	res := make([]string, len(list))
	for i, v := range list {
		b, err := protojson.Marshal(v)
		if err != nil {
			return nil, err
		}
		res[i] = string(b)
	}

	return res, nil
}
`

const tplMainGRPC = `// Command server serves the gRPC API of the {{.M.Database}} database.
//
//	go run ./cmd/server -addr :50051 -dsn "$DATABASE_URL"
//
// Server reflection is on, so grpcurl and grpcui work without the .proto files:
//
//	grpcurl -plaintext localhost:50051 list
package main

import (
	"context"
	"database/sql"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "{{.DriverImport}}"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"{{.M.Module}}/server"
)

func main() {
	addr := flag.String("addr", ":50051", "address to listen on")
	dsn := flag.String("dsn", os.Getenv("DATABASE_URL"), "data source name of the {{.SQLDriver}} driver (default $DATABASE_URL)")
	flag.Parse()

	db, err := sql.Open("{{.SQLDriver}}", *dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("database: %v", err)
	}

	lis, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}

	s := grpc.NewServer()
	server.Register(s, db)
	hs := health.NewServer()
	healthpb.RegisterHealthServer(s, hs)
	reflection.Register(s)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		hs.Shutdown()
		s.GracefulStop()
	}()

	log.Printf("gRPC %d services on %s", len(server.ServiceNames), lis.Addr())
	if err := s.Serve(lis); err != nil {
		log.Fatal(err)
	}
}
`

const tplMainConnect = `// Command server serves the Connect API of the {{.M.Database}} database:
// gRPC, gRPC-Web and HTTP/JSON on one port.
//
//	go run ./cmd/server -addr :8080 -dsn "$DATABASE_URL"
//	curl -H 'Content-Type: application/json' -d '{}' localhost:8080/{{.M.Package}}.<Table>Service/List<Table>
//
// Server reflection is on, so grpcurl and buf curl work without the .proto files.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"connectrpc.com/grpcreflect"
	_ "{{.DriverImport}}"

	"{{.M.Module}}/server"
)

func main() {
	addr := flag.String("addr", ":8080", "address to listen on")
	dsn := flag.String("dsn", os.Getenv("DATABASE_URL"), "data source name of the {{.SQLDriver}} driver (default $DATABASE_URL)")
	flag.Parse()

	db, err := sql.Open("{{.SQLDriver}}", *dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("database: %v", err)
	}

	mux := http.NewServeMux()
	server.Register(mux, db)
	reflector := grpcreflect.NewStaticReflector(server.ServiceNames...)
	mux.Handle(grpcreflect.NewHandlerV1(reflector))
	mux.Handle(grpcreflect.NewHandlerV1Alpha(reflector))

	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	srv.Protocols = new(http.Protocols)
	srv.Protocols.SetHTTP1(true)
	srv.Protocols.SetUnencryptedHTTP2(true) // gRPC without TLS

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	log.Printf("Connect %d services on %s", len(server.ServiceNames), *addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
`

const tplGoMod = `module {{.Module}}

go 1.26
`

const tplBuf = `# buf module of the {{.Database}} API, generated by dbEngine.
version: v2
modules:
  - path: proto
lint:
  use:
    - STANDARD
breaking:
  use:
    - FILE
`

const tplBufGen = `# Code generation for the {{.Database}} API, generated by dbEngine.
# The plugins are local binaries: make tools installs them.
version: v2
plugins:
  - local: protoc-gen-go
    out: gen
    opt: paths=source_relative
{{- if .IsGRPC}}
  - local: protoc-gen-go-grpc
    out: gen
    opt: paths=source_relative
{{- else}}
  - local: protoc-gen-connect-go
    out: gen
    opt: paths=source_relative
{{- end}}
`

const tplMakefile = `# {{.Database}} API ({{.Transport}}), generated by dbEngine.

.PHONY: tools generate lint breaking build run

tools:
	go install github.com/bufbuild/buf/cmd/buf@latest
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
{{- if .IsGRPC}}
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
{{- else}}
	go install connectrpc.com/connect/cmd/protoc-gen-connect-go@latest
{{- end}}

generate:
	buf generate
	go mod tidy

lint:
	buf lint

# breaking compares the API with the main branch.
breaking:
	buf breaking --against '.git#branch=main'

build: generate
	go build -o bin/server ./cmd/server

run: generate
	go run ./cmd/server
`

const tplReadme = "# {{.Database}} API\n\n" +
	"Generated by [dbEngine](https://github.com/ruslanBik4/dbEngine) from the {{.Database}} database ({{.Driver}}):\n" +
	"one Protocol Buffers service per table and a Go server over `database/sql`.\n" +
	"Transport: **{{if .IsGRPC}}gRPC (grpc-go){{else}}Connect (connect-go): gRPC, gRPC-Web and HTTP/JSON{{end}}**.\n\n" +
	"## Run\n\n```sh\nmake tools      # buf and the protoc plugins\nmake generate   # gen/ from proto/, go mod tidy\n" +
	"DATABASE_URL='...' make run\n```\n\n" +
	"`DATABASE_URL` is the data source name of the `{{.SQLDriverName}}` driver ({{.DriverModule}}).\n\n" +
	"## Layout\n\n" +
	"| path | |\n|---|---|\n" +
	"| `proto/{{.PkgPath}}/*.proto` | a row message and a service per table (package `{{.Package}}`) |\n" +
	"| `gen/` | code made by `buf generate`, not committed by default |\n" +
	"| `server/` | the services: `Register` adds all of them |\n" +
	"| `cmd/server` | opens the database and serves; edit freely |\n\n" +
	"## Services\n\n" +
	"| table | service | methods |\n|---|---|---|\n" +
	"{{range .Tables}}| {{.Name}} | `{{.Service}}` | {{range $i, $m := .Methods}}{{if $i}}, {{end}}{{$m}}{{end}} |\n{{end}}\n" +
	"- **Get / Delete** take the primary key and answer `NOT_FOUND` when there is no row.\n" +
	"- **List** pages with `page_size` (50 by default, at most 1000) and the opaque `next_page_token`.\n" +
	"- **Create** leaves out unset optional fields of columns with a default, and the generated key.\n" +
	"- **Update** changes the fields of `update_mask`, all non-key fields when it is empty.\n" +
	"- **Upsert** inserts or updates by the unique columns of the table.\n" +
	"- Constraint violations come back as `ALREADY_EXISTS`, `FAILED_PRECONDITION` or `INVALID_ARGUMENT`;\n" +
	"  other database errors are logged and answered as `INTERNAL`.\n\n" +
	"## Types\n\n" +
	"| column | field |\n|---|---|\n" +
	"| integers, floats, bool | int32 / int64 / uint32 / uint64, float / double, bool |\n" +
	"| decimal, numeric | string |\n| date / time | string `YYYY-MM-DD` / `HH:MM:SS[.ffffff]` |\n" +
	"| timestamp | google.protobuf.Timestamp |\n| json | google.protobuf.Value |\n" +
	"| uuid, enums and other types | string |\n| PostgreSQL arrays | repeated |\n\n" +
	"Nullable columns, columns with a default and generated keys are `optional`.\n\n" +
	"## Regenerating\n\n" +
	"dbEngine rewrites `proto/` and `server/` and keeps the other files. Field numbers are kept:\n" +
	"new columns get new numbers, dropped ones become `reserved`. Run `make breaking` to check.\n"
