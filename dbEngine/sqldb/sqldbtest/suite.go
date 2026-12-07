// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package sqldbtest is a conformance test suite for sqldb drivers: it runs the
// same schema, CRUD and query-builder scenario against a real database.
package sqldbtest

import (
	"context"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqldb"
)

// Table is the name of the table the suite creates and drops.
const Table = "it_users"

// Setup describes a database for Run.
type Setup struct {
	URL  string             // connection string
	Conn func() *sqldb.Conn // new unconnected connection
	// Create is the DDL of table it_users with columns:
	//   id     auto increment primary key
	//   name   varchar(100) NOT NULL
	//   email  varchar(100) NOT NULL, unique index it_users_email
	//   age    integer, nullable
	//   born   date, nullable
	Create []string
	Drop   string // DDL dropping it_users, must not fail when it is missing
}

// Run executes the whole scenario.
func Run(t *testing.T, s Setup) {
	ctx := context.Background()

	conn := s.Conn()
	require.NoError(t, conn.InitConn(ctx, s.URL))
	_ = conn.ExecDDL(ctx, s.Drop)
	for _, ddl := range s.Create {
		require.NoError(t, conn.ExecDDL(ctx, ddl))
	}
	t.Cleanup(func() { _ = conn.ExecDDL(context.Background(), s.Drop); _ = conn.Close() })

	cfg := dbEngine.CfgDB{Url: s.URL, GetSchema: &struct{}{}}
	db, err := dbEngine.NewDB(context.WithValue(ctx, dbEngine.DB_SETTING, cfg), s.Conn())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Conn.(*sqldb.Conn).Close() })

	t.Run("schema", func(t *testing.T) { schema(t, db) })
	users := db.Tables[Table]
	require.NotNil(t, users, "table %s not read", Table)

	t.Run("crud", func(t *testing.T) { crud(t, ctx, users) })
	t.Run("conditions", func(t *testing.T) { conditions(t, ctx, users) })
	t.Run("scan", func(t *testing.T) { scan(t, ctx, db, users) })
	t.Run("errors", func(t *testing.T) { failures(t, ctx, db, users) })
}

func schema(t *testing.T, db *dbEngine.DB) {
	assert.NotEmpty(t, db.Name)
	users, ok := db.Tables[Table]
	require.True(t, ok)

	names := make([]string, 0)
	for _, col := range users.Columns() {
		names = append(names, col.Name())
	}
	assert.Equal(t, []string{"id", "name", "email", "age", "born"}, names)

	id := users.FindColumn("id")
	require.NotNil(t, id)
	assert.True(t, id.Primary(), "id is primary")
	assert.True(t, id.AutoIncrement(), "id is auto increment")

	assert.False(t, users.FindColumn("name").IsNullable())
	assert.True(t, users.FindColumn("age").IsNullable())
	assert.True(t, users.FindColumn("name").Required())
	assert.False(t, users.FindColumn("age").Required())

	ind := users.FindIndex("it_users_email")
	require.NotNil(t, ind, "unique index it_users_email, have %v", users.Indexes())
	assert.True(t, ind.Unique)
	assert.Equal(t, []string{"email"}, ind.Columns)
}

func names(t *testing.T, ctx context.Context, users dbEngine.Table, options ...dbEngine.BuildSqlOptions) []string {
	t.Helper()
	res := make([]string, 0)
	err := users.SelectAndRunEach(ctx, func(values []any, _ []dbEngine.Column) error {
		res = append(res, values[0].(string))
		return nil
	}, append([]dbEngine.BuildSqlOptions{dbEngine.ColumnsForSelect("name")}, options...)...)
	require.NoError(t, err)

	return res
}

func crud(t *testing.T, ctx context.Context, users dbEngine.Table) {
	born := time.Date(1990, 5, 17, 0, 0, 0, 0, time.UTC)
	for i, u := range []struct {
		name, email string
		age         any
	}{
		{"Ann", "ann@example.com", 34},
		{"Bob", "bob@example.com", 17},
		{"Eve", "eve@example.com", nil},
		{"Dan", "dan@example.org", 51},
	} {
		id, err := users.Insert(ctx,
			dbEngine.Columns("name", "email", "age", "born"),
			dbEngine.Values(u.name, u.email, u.age, born))
		require.NoError(t, err)
		assert.EqualValues(t, i+1, id, "new id of %s", u.name)
	}

	n, err := users.Update(ctx, dbEngine.Columns("age"), dbEngine.Where("name"), dbEngine.Values(41, "Eve"))
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)

	// conflict on the unique email index updates the row
	_, err = users.Upsert(ctx,
		dbEngine.Columns("name", "email", "age"),
		dbEngine.Values("Bob Smith", "bob@example.com", 18))
	require.NoError(t, err)
	assert.Equal(t, []string{"Bob Smith"}, names(t, ctx, users, dbEngine.Where("email"), dbEngine.Args("bob@example.com")))

	// a new email inserts
	_, err = users.Upsert(ctx,
		dbEngine.Columns("name", "email", "age"),
		dbEngine.Values("Joe", "joe@example.com", 25))
	require.NoError(t, err)

	// duplicates are ignored
	_, err = users.Insert(ctx,
		dbEngine.Columns("name", "email"),
		dbEngine.Values("Ann again", "ann@example.com"),
		dbEngine.InsertOnConflictDoNothing())
	require.NoError(t, err)
	assert.Equal(t, []string{"Ann"}, names(t, ctx, users, dbEngine.Where("email"), dbEngine.Args("ann@example.com")))

	n, err = users.Delete(ctx, dbEngine.Where("name"), dbEngine.Args("Joe"))
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)
}

func conditions(t *testing.T, ctx context.Context, users dbEngine.Table) {
	all := []string{"Ann", "Bob Smith", "Dan", "Eve"}
	assert.Equal(t, all, names(t, ctx, users, dbEngine.OrderBy("name")))

	assert.Equal(t, []string{"Ann", "Dan", "Eve"},
		names(t, ctx, users, dbEngine.Where(">=age"), dbEngine.Args(30), dbEngine.OrderBy("name")))
	assert.Equal(t, []string{"Eve", "Ann"},
		names(t, ctx, users, dbEngine.Where("<age"), dbEngine.Args(50), dbEngine.OrderBy("age desc"),
			dbEngine.FetchOnlyRows(2)))
	assert.Equal(t, []string{"Dan", "Eve"},
		names(t, ctx, users, dbEngine.OrderBy("name"), dbEngine.Offset(2)))
	assert.Equal(t, []string{"Bob Smith", "Dan"},
		names(t, ctx, users, dbEngine.OrderBy("name"), dbEngine.Offset(1), dbEngine.FetchOnlyRows(2)))

	// slices: IN (...)
	assert.Equal(t, []string{"Ann", "Eve"},
		names(t, ctx, users, dbEngine.Where("id"), dbEngine.Args([]int{1, 3}), dbEngine.OrderBy("id")))
	assert.Empty(t, names(t, ctx, users, dbEngine.Where("id"), dbEngine.Args([]int{})))

	// regular expressions
	assert.Equal(t, []string{"Ann"}, names(t, ctx, users, dbEngine.Where("~name"), dbEngine.Args("^An")))
	assert.Empty(t, names(t, ctx, users, dbEngine.Where("~name"), dbEngine.Args("^an")))
	assert.Equal(t, []string{"Ann"}, names(t, ctx, users, dbEngine.Where("~*name"), dbEngine.Args("^an")))
	assert.Equal(t, []string{"Dan"}, names(t, ctx, users, dbEngine.Where("$email"), dbEngine.Args("org")))
	assert.Equal(t, []string{"Bob Smith"}, names(t, ctx, users, dbEngine.Where("^name"), dbEngine.Args("Smi")))

	// nil and "is null"
	assert.Empty(t, names(t, ctx, users, dbEngine.Where("age"), dbEngine.Args(nil)))
	assert.Len(t, names(t, ctx, users, dbEngine.Where("age"), dbEngine.Args("is not null")), 4)

	// template with a repeated placeholder
	assert.Equal(t, []string{"Bob Smith", "Dan", "Eve"},
		names(t, ctx, users, dbEngine.Where("(age < %s OR age > %[1]s + 10)"), dbEngine.Args(30), dbEngine.OrderBy("name")))
}

type user struct {
	ID   int64
	Name string
	Born time.Time
}

func (u *user) GetFields(columns []dbEngine.Column) []any {
	fields := make([]any, len(columns))
	for i, col := range columns {
		switch col.Name() {
		case "id":
			fields[i] = &u.ID
		case "name":
			fields[i] = &u.Name
		case "born":
			fields[i] = &u.Born
		}
	}

	return fields
}

func scan(t *testing.T, ctx context.Context, db *dbEngine.DB, users dbEngine.Table) {
	u := &user{}
	require.NoError(t, users.SelectOneAndScan(ctx, u,
		dbEngine.ColumnsForSelect("id", "name", "born"), dbEngine.Where("email"), dbEngine.Args("dan@example.org")))
	assert.Equal(t, "Dan", u.Name)
	assert.EqualValues(t, 4, u.ID)
	assert.Equal(t, "1990-05-17", u.Born.Format(time.DateOnly))

	got := make([]string, 0)
	require.NoError(t, users.SelectAndScanEach(ctx, func() error {
		got = append(got, u.Name)
		return nil
	}, u, dbEngine.ColumnsForSelect("id", "name"), dbEngine.OrderBy("id")))
	assert.Equal(t, []string{"Ann", "Bob Smith", "Eve", "Dan"}, got)

	var m map[string]any
	require.NoError(t, users.SelectOneAndScan(ctx, &m,
		dbEngine.ColumnsForSelect("name", "age"), dbEngine.Where("id"), dbEngine.Args(1)))
	assert.Equal(t, "Ann", m["name"])
	assert.EqualValues(t, 34, toInt(m["age"]))

	rows, err := db.Conn.SelectToMaps(ctx, "SELECT name FROM "+Table+" ORDER BY name")
	require.NoError(t, err)
	require.Len(t, rows, 4)
	assert.Equal(t, "Ann", rows[0]["name"])

	list, cols, err := db.Conn.SelectToMultiDimension(ctx, "SELECT id, name FROM "+Table+" ORDER BY id")
	require.NoError(t, err)
	assert.Len(t, list, 4)
	assert.Equal(t, []string{"id", "name"}, []string{cols[0].Name(), cols[1].Name()})
}

func toInt(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int32:
		return int64(n)
	case float64:
		return int64(n)
	case string:
		var i int64
		for _, c := range n {
			if c < '0' || c > '9' {
				break
			}
			i = i*10 + int64(c-'0')
		}
		return i
	default:
		return -1
	}
}

func failures(t *testing.T, ctx context.Context, db *dbEngine.DB, users dbEngine.Table) {
	_, err := users.Update(ctx, dbEngine.Columns("name"), dbEngine.Where("nickname"), dbEngine.Values("x", "y"))
	var notFound *dbEngine.ErrNotFoundColumn
	assert.ErrorAs(t, err, &notFound)

	dir := t.TempDir()
	cfg := dbEngine.CfgDB{Url: "", GetSchema: &struct{}{}, PathCfg: &dir}
	_, err = dbEngine.NewDB(context.WithValue(ctx, dbEngine.DB_SETTING, cfg), db.Conn.(*sqldb.Conn))
	assert.ErrorIs(t, err, dbEngine.ErrMigrationsNotSupported)

	// Excluded hides tables
	cfg = dbEngine.CfgDB{Url: "", GetSchema: &struct{}{}, Excluded: []string{"^it_"}}
	tables := make([]string, 0)
	_, list, _, _, err := db.Conn.GetSchema(ctx, &cfg)
	require.NoError(t, err)
	for name := range list {
		if strings.HasPrefix(name, "it_") {
			tables = append(tables, name)
		}
	}
	sort.Strings(tables)
	assert.Empty(t, tables)
}
