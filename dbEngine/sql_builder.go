// Copyright 2020 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dbEngine

import (
	"fmt"
	"go/types"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pkg/errors"

	"github.com/ruslanBik4/logs"
)

// SQLBuilder implement sql native constructor
type SQLBuilder struct {
	Args          []any
	columns       []string
	excluded      []string
	filter        []string
	posFilter     int
	Table         Table
	onConflict    string
	OrderBy       []string
	Offset, Limit int
}

// NewSQLBuilder create SQLBuilder for table
func NewSQLBuilder(t Table, Options ...BuildSqlOptions) (*SQLBuilder, error) {
	b := &SQLBuilder{Table: t}
	for _, setOption := range Options {
		err := setOption(b)
		if err != nil {
			return nil, errors.Wrap(err, "setOption")
		}
	}

	return b, nil
}

// InsertSql construct insert sql
func (b SQLBuilder) InsertSql() (string, error) {
	if len(b.columns) != len(b.Args) {
		return "", NewErrWrongArgsLen(b.Table.Name(), b.columns, b.Args)
	}

	if b.onConflict != "" && b.Dialect() != PostgreSQL {
		if b.onConflict != "DO NOTHING" {
			return "", errors.Errorf("%s: only InsertOnConflictDoNothing is supported for Insert, use Upsert", b.Dialect().Name())
		}
		if err := b.fillConflictTarget(); err != nil {
			return "", err
		}
		b.Select() // fill columns

		return b.Dialect().Upsert(b.Table.Name(), b.columns, b.filter, nil), nil
	}

	return b.insertSql(), nil
}

func (b SQLBuilder) insertSql() string {
	return fmt.Sprintf(`INSERT INTO %s(%s) VALUES (%s) %s`, b.Table.Name(), b.Select(), b.values(), b.OnConflict())
}

// UpdateSql construct update sql
func (b SQLBuilder) UpdateSql() (string, error) {
	if len(b.columns)+len(b.filter) != len(b.Args) {
		return "", NewErrWrongArgsLen(b.Table.Name(), b.columns, b.Args)
	}

	s, err := b.Set()
	if err != nil {
		return "", err
	}
	return "UPDATE " + b.Table.Name() + s + b.Where(), nil
}

func (b SQLBuilder) upsertSql() (string, error) {
	s, err := b.SetUpsert()
	if err != nil {
		return "", err
	}
	return " DO UPDATE" + s, nil
}

// UpsertSql perform sql-script for insert with update according onConflict
func (b SQLBuilder) UpsertSql() (string, error) {
	if len(b.columns) != len(b.Args) {
		return "", NewErrWrongArgsLen(b.Table.Name(), b.columns, b.Args)
	}

	if len(b.filter) == 0 {
		if err := b.fillConflictTarget(); err != nil {
			return "", err
		}
	}

	if d := b.Dialect(); d != PostgreSQL {
		if b.onConflict != "" && b.onConflict != "DO NOTHING" {
			b.filter = strings.Split(b.onConflict, ",")
		}
		if len(b.filter) == 0 {
			return b.insertSql(), nil
		}
		b.Select() // fill columns
		update, err := b.upsertColumns()
		if err != nil {
			return "", err
		}
		if b.onConflict == "DO NOTHING" {
			update = nil
		}

		return d.Upsert(b.Table.Name(), b.columns, b.filter, update), nil
	}

	if b.onConflict == "" {
		if len(b.filter) == 0 {
			return b.insertSql(), nil
		}

		onConflict := strings.Join(b.filter, ",")
		b.onConflict = onConflict
	}

	s := b.insertSql()
	b.posFilter = 0

	u, err := b.upsertSql()
	if err != nil {
		return "", err
	}

	return s + u, nil
}

// DeleteSql construct delete sql
func (b SQLBuilder) DeleteSql() (string, error) {
	// todo check routine
	if len(b.filter)+strings.Count(b.Table.Name(), "$") != len(b.Args) {
		return "", NewErrWrongArgsLen(b.Table.Name(), b.filter, b.Args)
	}

	sql := "DELETE FROM " + b.Table.Name() + b.Where()

	return sql, nil
}

// SelectSql construct select sql
func (b *SQLBuilder) SelectSql() (string, error) {
	// todo check routine
	lenFilter := len(b.filter) + strings.Count(b.Table.Name(), "$")
	if lenFilter != len(b.Args) {
		// dec counter by filter without params
		for _, name := range b.filter {
			yes, hasTempl := b.isComplexCondition(name)
			if yes && !hasTempl {
				lenFilter--
			}
		}
		if lenFilter != len(b.Args) {
			return "", NewErrWrongArgsLen(b.Table.Name(), b.filter, b.Args)
		}
	}

	sql := "SELECT " + b.Select() + " FROM " + b.Table.Name() + b.Where()

	if len(b.OrderBy) > 0 {
		// todo add column checking
		sql += " order by " + strings.Join(slices.Collect(func(yield func(string) bool) {
			for _, order := range b.OrderBy {
				name, hasDesc := strings.CutSuffix(order, " desc")
				if b.Table.FindColumn(name) == nil {
					logs.ErrorLog(ErrNotFoundColumn{
						Table:  b.Table.Name(),
						Column: name,
					})
				}

				name = b.convertColumnName(name)
				if hasDesc {
					name += " desc"
				}
				if !yield(name) {
					return
				}
			}
		}), ",")
	}

	sql += b.Dialect().Paging(b.Offset, b.Limit)

	return sql, nil
}

// SelectColumns construct select clause for sql
func (b *SQLBuilder) SelectColumns() []Column {
	if b.Table == nil {
		return nil
	}

	if len(b.columns) == 0 {
		selectColumns := make([]Column, len(b.Table.Columns()))
		for i, col := range b.Table.Columns() {
			selectColumns[i] = col
		}

		return selectColumns
	}

	selectColumns := make([]Column, len(b.columns))
	for i, name := range b.columns {
		col, ok := CheckColumn(name, b.Table)
		if ok {
			selectColumns[i] = col
		} else {
			logs.ErrorLog(NewErrNotFoundColumn(b.Table.Name(), name))
		}
	}

	return selectColumns
}

// CheckColumn check ddl for consists any columns of table
func CheckColumn(ddl string, table Table) (col Column, trueColumn bool) {
	fullStr := regColumns.FindAllStringSubmatch(ddl, -1)
	if len(fullStr) > 0 {
		for _, list := range fullStr {
			if len(list) > 0 {
				col, trueColumn = checkParams(strings.Split(list[len(list)-1], ","), table)
				if trueColumn {
					return
				}
			}
		}

		return nil, false
	}

	name := shrinkColName(ddl)
	col = table.FindColumn(name)
	if !strings.Contains(name, " as ") && col == nil {
		return nil, false
	}

	return col, true
}

func checkParams(columns []string, table Table) (Column, bool) {
	for _, colName := range columns {
		name := strings.TrimSpace(colName)
		if strings.HasPrefix(name, "'") {
			continue
		}

		col := table.FindColumn(shrinkColName(name))
		if col != nil {
			return col, true
		}
	}

	return nil, false
}

func shrinkColName(name string) string {
	return strings.TrimSpace(strings.Split(name, "::")[0])
}

// Select return select clause of sql query
func (b *SQLBuilder) Select() string {
	if len(b.columns) == 0 {
		if b.Table != nil && len(b.Table.Columns()) > 0 {
			b.fillColumnsFromTable()
		} else {
			// todo - chk for insert request
			return "*"
		}
	}

	// collect column names as SQL term
	return strings.Join(slices.Collect(func(yield func(string) bool) {
		for _, name := range b.columns {
			if !yield(b.convertColumnName(name)) {
				return
			}
		}
	}), ",")
}

func (b *SQLBuilder) convertColumnName(name string) string {
	if strings.IndexRune(name, ' ') > 0 && !b.isComplexWhereTerm(name) {
		name = b.Dialect().QuoteIdent(name)
	}
	return name
}

func (b *SQLBuilder) isComplexWhereTerm(name string) bool {
	return strings.Contains(name, " as ") ||
		strings.Contains(name, " is ") ||
		slices.ContainsFunc(operatorSymbols, func(r rune) bool {
			return strings.IndexRune(name, r) > 0
		})
}

func (b *SQLBuilder) fillColumnsFromTable() {
	b.columns = slices.Collect(func(yield func(string) bool) {
		for _, col := range b.Table.Columns() {
			if !yield(col.Name()) {
				return
			}
		}
	})
}

// Set return SET clause of SQL update query
func (b *SQLBuilder) Set() (string, error) {
	s, comma := " SET ", ""
	if len(b.columns) == 0 {
		return "", errors.Wrap(NewErrWrongType("columns list", "update", "nil"),
			"Set")
	}

	for _, name := range b.columns {
		b.posFilter++
		s += fmt.Sprintf(comma+" %s=$%d", name, b.posFilter)
		comma = ","
	}

	return s, nil
}

// SetUpsert return SET clause of sql query for handling error on insert
func (b *SQLBuilder) SetUpsert() (string, error) {
	s, comma := " SET", " "
	if len(b.columns) == 0 {
		if b.Table != nil && len(b.Table.Columns()) > 0 {
			b.fillColumnsFromTable()
		} else {
			return "", errors.Wrap(NewErrWrongType("columns list", "table", "nil"),
				"SetUpsert")
		}
	}

	update, err := b.upsertColumns()
	if err != nil {
		return "", err
	}
	for _, name := range update {
		s += fmt.Sprintf(comma+"%s=EXCLUDED.%[1]s", name)
		comma = ", "
	}

	return s, nil
}

// upsertColumns returns the columns an upsert updates: all except the conflict target.
func (b *SQLBuilder) upsertColumns() ([]string, error) {
	update := make([]string, 0, len(b.columns))
	for _, name := range b.columns {
		if !b.isConflictColumn(name) {
			update = append(update, name)
		}
	}

	return update, nil
}

// isConflictColumn reports whether column name belongs to the conflict target
// (onConflict or a filter column), which an upsert doesn't update.
func (b *SQLBuilder) isConflictColumn(name string) bool {
	matches := func(key string) bool { return key == name || b.chkFilter(key, name) }

	return matches(b.onConflict) || slices.ContainsFunc(b.filter, matches)
}

// fillConflictTarget sets filter to the primary key columns among the inserted
// columns or, when there are none, to the first unique index.
func (b *SQLBuilder) fillConflictTarget() error {
	b.filter = make([]string, 0)

	for _, name := range b.columns {
		if col := b.Table.FindColumn(name); col == (Column)(nil) {
			return NewErrNotFoundColumn(b.Table.Name(), name)
		} else if col.Primary() {
			b.filter = append(b.filter, name)
		}
	}
	if len(b.filter) == 0 {
		// a unique index made of inserted columns can detect the conflict
		for _, ind := range b.Table.Indexes() {
			if ind.Unique && strings.TrimSpace(ind.Expr) == "" && len(ind.Columns) > 0 &&
				!slices.ContainsFunc(ind.Columns, func(name string) bool { return !slices.Contains(b.columns, name) }) {
				b.filter = append(b.filter, strings.Join(ind.Columns, ","))
				return nil
			}
		}

		for _, ind := range b.Table.Indexes() {
			// we get first unique index for onConflict
			if ind.Unique {
				if strings.TrimSpace(ind.Expr) > "" {
					b.filter = append(b.filter, ind.Expr)
				} else {
					b.filter = append(b.filter, strings.Join(ind.Columns, ","))
				}
				break
			}
		}
	}

	return nil
}

// Dialect of the builder's table (PostgreSQL by default).
func (b *SQLBuilder) Dialect() Dialect {
	if b.Table == nil {
		return PostgreSQL
	}

	return DialectOf(b.Table)
}

func (b *SQLBuilder) chkFilter(filter, name string) bool {
	if parts := regColumn.FindAllString(filter, -1); len(parts) > 0 {
		if slices.Contains(parts, name) {
			return true
		}
	}

	return false
}

// Where return where-clause of sql query
func (b *SQLBuilder) Where() string {

	where := slices.Collect(func(yield func(string) bool) {
		for _, name := range b.filter {
			isComplexCondition, hasTpl := b.isComplexCondition(name)
			// 'is null, 'is not null', 'CASE WHEN ...END' write as is when they not consist of '%s'
			if isComplexCondition && !hasTpl {
				if !yield(b.convertColumnName(name)) {
					return
				}
				continue
			}

			b.posFilter++

			if !yield(b.writeCondition(name, hasTpl)) {
				return
			}
		}
	})
	if len(where) > 0 {
		return " WHERE " + strings.Join(where, " AND ")
	}

	return ""
}

func (b *SQLBuilder) isComplexCondition(name string) (bool, bool) {
	isComplexCondition := strings.IndexRune(name, ' ') > 0 && b.isComplexWhereTerm(name)
	return isComplexCondition, isComplexCondition && strings.Contains(name, "%s")
}

func (b *SQLBuilder) writeCondition(name string, hasTpl bool) string {
	switch pre := name[0]; {
	case isOperator(pre):
		preStr := string(pre)
		switch {
		case isOperatorPre(name[1]):
			preStr += string(name[1])
			name = name[2:]
		default:
			name = name[1:]
		}

		name = b.convertColumnName(name)
		d, param := b.Dialect(), "$"+strconv.Itoa(b.posFilter)
		switch pre {
		case '$':
			return d.Regex(name, d.Concat("'.*'", param, "'$'"), false)
		case '^':
			return d.Regex(name, d.Concat("'^.*'", param), false)
		case '*':
			return d.Regex(name, d.Concat("'^.*'", param), true)
		case '!':
			return fmt.Sprintf("%s !~ concat('^.*', $%d)", name, b.posFilter)
		default:
			switch preStr {
			case "~":
				return d.Regex(name, param, false)
			case "~*":
				return d.Regex(name, param, true)
			}
			return fmt.Sprintf("%s %s $%d", name, preStr, b.posFilter)
		}

	default:
		return b.chkSpecialParams(name, hasTpl)
	}
}

// chkSpecialParams get condition for WHERE include complex params as:
// 'is null, 'is not null'
// in (select ... from ... where field = {param})
func (b *SQLBuilder) chkSpecialParams(name string, hasTpl bool) string {

	cond := "$%[1]d"
	var isArray bool
	var column Column
	if table := b.Table; table != nil {
		column = table.FindColumn(name)
		col, ok := column.(interface{ IsArray() bool })
		isArray = ok && col.IsArray()
	}

	if !hasTpl {
		name = b.convertColumnName(name)
	}
	switch arg := b.Args[b.posFilter-1].(type) {
	case nil:
		cond = "is null"

	case []int, []int8, []int16, []int32, []int64, []float32, []float64, []string, types.Slice, []time.Time, []*time.Time,
		pgtype.Array[any]:
		//, pgtype.Array, pgtype.Int4Array, pgtype.Int8Array, pgtype.DateArray,
		//pgtype.TimestampArray, pgtype.TimestamptzArray,
		//pgtype.Float4Array, pgtype.Float8Array, pgtype.NumericArray, pgtype.BPCharArray, pgtype.TextArray:
		// todo: chk column type
		if isArray {
			return fmt.Sprintf("%s@>$%d", name, b.posFilter)
		}
		cond = "ANY($%[1]d)"

	case pgtype.Range[any]:
		//], pgtype.Int4range, pgtype.Int8range, *pgtype.Numrange, *pgtype.Int4range, *pgtype.Int8range:

		switch arg.Lower.(type) {
		case int, int8, int16, int32, int64:

			return fmt.Sprintf("%s::numeric<@($%d::numrange)", name, b.posFilter)

		case pgtype.Date:
			return b.dateRangeChk(name, arg, column)

		case *pgtype.Date:
			return b.dateRangeChk(name, arg, column)
		}

	case string:
		if strings.Contains(arg, "is ") {
			cond = arg
		}
	default:
		//logs.StatusLog("%T %[1]t", arg)
	}

	if strings.Contains(cond, "is ") {
		// rm agr from slice
		b.posFilter--
		b.Args = rmElem(b.Args, b.posFilter)
		// condition without psql params
		return name + " " + cond
	}

	// format tpl
	if hasTpl {
		cond = fmt.Sprintf(name, cond)
	} else {
		cond = name + "=" + cond
	}

	return fmt.Sprintf(cond, b.posFilter)
}

func (b *SQLBuilder) dateRangeChk(name string, arg pgtype.Range[any], column Column) string {
	switch column.Type() {
	case "date":
		return fmt.Sprintf("%s<@($%d::daterange)", name, b.posFilter)

	case "timestamptz":
		//b.Args[b.posFilter-1] = &pgtype.Tstzrange{
		//	Lower: pgtype.Timestamptz{
		//		Time:             arg.Lower.Time,
		//		Status:           arg.Lower.Status,
		//		InfinityModifier: arg.Lower.InfinityModifier,
		//	},
		//	Upper: pgtype.Timestamptz{
		//		Time:             arg.Upper.Time,
		//		Status:           arg.Upper.Status,
		//		InfinityModifier: arg.Upper.InfinityModifier,
		//	},
		//	LowerType: arg.LowerType,
		//	UpperType: arg.UpperType,
		//	Status:    arg.Status,
		//}
		return fmt.Sprintf("%s<@$%d::tsrange", name, b.posFilter)

	case "timestamp":
		//b.Args[b.posFilter-1] = &pgtype.Tsrange{
		//	Lower: pgtype.Timestamp{
		//		Time:             arg.Lower.Time,
		//		Status:           arg.Lower.Status,
		//		InfinityModifier: arg.Lower.InfinityModifier,
		//	},
		//	Upper: pgtype.Timestamp{
		//		Time:             arg.Upper.Time,
		//		Status:           arg.Upper.Status,
		//		InfinityModifier: arg.Upper.InfinityModifier,
		//	},
		//	LowerType: arg.LowerType,
		//	UpperType: arg.UpperType,
		//	Status:    arg.Status,
		//}
		return fmt.Sprintf("%s<@$%d::tsrange", name, b.posFilter)

	case "daterange":
		return fmt.Sprintf("%s=$%d::daterange", name, b.posFilter)

	default:
		return ""
	}
}

func rmElem(a []any, i int) []any {
	if i < len(a)-1 {
		copy(a[i:], a[i+1:])
	}
	a[len(a)-1] = 0 // or the zero value of T
	return a[:len(a)-1]
}

// OnConflict return sql-text for handling error on insert
func (b *SQLBuilder) OnConflict() string {
	if b.onConflict == "" {
		return ""
	}

	if b.onConflict == "DO NOTHING" {
		return "ON CONFLICT " + b.onConflict
	}

	return "ON CONFLICT (" + b.onConflict + ")"
}

func (b *SQLBuilder) values() string {
	s, comma := "", ""
	for range b.Args {
		b.posFilter++
		s += fmt.Sprintf("%s$%d", comma, b.posFilter)
		comma = ","
	}

	return s
}

var operatorSymbols = []rune{'>', '<', '$', '~', '^', '@', '&', '+', '-', '*', '#', '=', '&', '|'}

func isOperatorPre(s uint8) bool {
	switch s {
	case '=', '>', '<', '&', '|', '#', '*', '!':
		return true
	default:
		return false
	}

}

func isOperator(s uint8) bool {
	switch s {
	case '>', '<', '$', '~', '^', '@', '&', '+', '-', '*', '#':
		return true
	default:
		return false
	}
}

// BuildSqlOptions set addition property on SQLbuilder
type BuildSqlOptions func(b *SQLBuilder) error

// ColumnsForSelect set columns for SQLBuilder
func ColumnsForSelect(columns ...string) BuildSqlOptions {
	return func(b *SQLBuilder) error {

		b.columns = columns

		return nil
	}
}

// Columns set inserted columns for SQLBuilder
func Columns(columns ...string) BuildSqlOptions {
	return ColumnsForSelect(columns...)
}

//:nolint

// Args set slice of arguments sql request
func Args(args ...any) BuildSqlOptions {
	return func(b *SQLBuilder) error {

		b.Args = args

		return nil
	}
}

// ArgsForSelect set slice of arguments sql request
func ArgsForSelect(args ...any) BuildSqlOptions {
	return func(b *SQLBuilder) error {

		b.Args = args

		return nil
	}
}

// Values set values sql insert
func Values(values ...any) BuildSqlOptions {
	return ArgsForSelect(values...)
}

// WhereForSelect set columns for WHERE clause
// may consisted first symbol as conditions rule:
//
//	'>', '<', '$', '~', '^', '@', '&', '+', '-', '*'
//
// that will replace equals condition, instead:
//
//	field_name = $1
//	write:
//	field_name > $1, field_name < $1, etc
func WhereForSelect(columns ...string) BuildSqlOptions {
	return Where(columns...)
}

var regPSQLParams = regexp.MustCompile(`^(Any\()?\$(\d+)(\))?$`)
var regPSQLDigits = regexp.MustCompile(`^-?[\d.,]+$`)

// Where is short alias for WhereForSelect
func Where(columns ...string) BuildSqlOptions {
	return func(b *SQLBuilder) error {

		b.filter = make([]string, len(columns))
		if b.Table != nil {
			for _, column := range columns {
				for token := range strings.SplitSeq(column, " ") {
					switch strings.ToUpper(token) {
					case "IN", "IS", "OR", "AND", "CASE", "WHEN", "THEN", "ELSE", "END", "FROM", "WHERE", "=", "(", ")", "TRUE", "FALSE":
						continue
					}

					name := token
					switch {
					case regPSQLParams.MatchString(token):
						continue

					//case i > 1:
					//	if regFieldName.MatchString(name) && b.Table.FindColumn(name) == nil {
					//		return NewErrNotFoundColumn(b.Table.Name(), name)
					//	}
					//	continue

					case isOperator(name[0]):
						if len(name) == 1 {
							continue
						}

						if isOperatorPre(name[1]) {
							name = name[2:]
						} else {
							name = name[1:]
						}

						// standalone operator of a complex condition: '>=', '<>', '<=' ...
						if name == "" {
							continue
						}

					case strings.HasPrefix(name, "%") || strings.HasPrefix(name, "'") ||
						regPSQLDigits.MatchString(name):
						continue

					case strings.HasPrefix(name, "("):
						name = strings.Trim(name, "()")

					case strings.HasSuffix(name, ")"):
						name = strings.Trim(name, ")")

					}

					// a number written next to brackets: '10)', '(1'
					if regPSQLDigits.MatchString(name) {
						continue
					}

					if tt := strings.Split(name, "="); len(tt) == 2 {
						name = tt[0]
					}

					if tokens := strings.Split(name, "::"); len(tokens) > 1 {
						name = tokens[0]
					}

					if b.Table.FindColumn(name) == nil {
						return NewErrNotFoundColumn(b.Table.Name(), name)
					}
				}
			}
		}

		b.filter = columns

		return nil
	}
}

// Excluded parameter for sql query
func Excluded(columns ...string) BuildSqlOptions {
	return func(b *SQLBuilder) error {
		b.excluded = columns
		return nil
	}
}

// OrderBy parameter for sql query
func OrderBy(columns ...string) BuildSqlOptions {
	return func(b *SQLBuilder) error {

		b.OrderBy = columns

		return nil
	}
}

// InsertOnConflict parameter for sql query
func InsertOnConflict(onConflict string) BuildSqlOptions {
	return func(b *SQLBuilder) error {

		b.onConflict = onConflict

		return nil
	}
}

// InsertOnConflictDoNothing parameter for sql query
func InsertOnConflictDoNothing() BuildSqlOptions {
	return func(b *SQLBuilder) error {

		b.onConflict = "DO NOTHING"

		return nil
	}
}

// FetchOnlyRows parameter for sql query
func FetchOnlyRows(i int) BuildSqlOptions {
	return func(b *SQLBuilder) error {

		b.Limit = i

		return nil
	}
}

// Offset parameter for sql query
func Offset(i int) BuildSqlOptions {
	return func(b *SQLBuilder) error {

		b.Offset = i

		return nil
	}
}
