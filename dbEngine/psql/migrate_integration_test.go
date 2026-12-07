// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package psql_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/psql"
)

// Integration tests run against DATABASE_URL and are skipped without it:
//
//	DATABASE_URL=postgres://postgres:postgres@localhost:5432/dbengine?sslmode=disable go test ./dbEngine/psql/
func databaseURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not set")
	}

	return url
}

// migrate writes files (relative path -> content) into a temp cfg folder and opens the DB with it.
func migrate(t *testing.T, ctx context.Context, files map[string]string) *dbEngine.DB {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}

	cfg := dbEngine.CfgDB{Url: databaseURL(t), GetSchema: &struct{}{}, PathCfg: &dir}
	db, err := dbEngine.NewDB(context.WithValue(ctx, dbEngine.DB_SETTING, cfg), psql.NewConn(nil, nil, nil))
	require.NoError(t, err)
	t.Cleanup(func() { db.Conn.(*psql.Conn).Close() })

	return db
}

func exec(t *testing.T, ctx context.Context, sql string) {
	t.Helper()
	conn := psql.NewConn(nil, nil, nil)
	require.NoError(t, conn.InitConn(ctx, databaseURL(t)))
	defer conn.Close()
	require.NoError(t, conn.ExecDDL(ctx, sql))
}

func columnType(t *testing.T, ctx context.Context, db *dbEngine.DB, table, column string) (typ, def string) {
	t.Helper()
	res, err := db.Conn.SelectToMap(ctx,
		`SELECT format_type(a.atttypid, a.atttypmod) AS typ, coalesce(pg_get_expr(d.adbin, d.adrelid), '') AS def
		 FROM pg_attribute a LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		 WHERE a.attrelid = $1::regclass AND a.attname = $2`, table, column)
	require.NoError(t, err)

	return res["typ"].(string), res["def"].(string)
}

func TestMigrate_arrayColumns(t *testing.T) {
	ctx := context.Background()
	const table = "it_migrate_arrays"
	exec(t, ctx, "DROP TABLE IF EXISTS "+table)
	t.Cleanup(func() { exec(t, context.Background(), "DROP TABLE IF EXISTS "+table) })

	v1 := `CREATE TABLE it_migrate_arrays (
    id     integer NOT NULL,
    creds  jsonb   NOT NULL DEFAULT '[]',
    notes  jsonb[] NOT NULL DEFAULT '{}',
    labels text[]  NOT NULL DEFAULT '{}',
    total  integer NOT NULL DEFAULT 0,
    PRIMARY KEY (id)
);
INSERT INTO it_migrate_arrays VALUES (1, '[1]', ARRAY['{"a": 1}'::jsonb, '{"b": 2}'::jsonb], '{x,y}', 5);`
	migrate(t, ctx, map[string]string{"table/" + table + ".ddl": v1})

	// unchanged file: nothing must be altered (the '[]' default must not look like an array)
	db := migrate(t, ctx, map[string]string{"table/" + table + ".ddl": v1})
	typ, def := columnType(t, ctx, db, table, "creds")
	assert.Equal(t, "jsonb", typ)
	assert.Equal(t, "'[]'::jsonb", def)

	v2 := strings.NewReplacer(
		"notes  jsonb[] NOT NULL DEFAULT '{}'", "notes  jsonb   NOT NULL DEFAULT '[]'",
		"labels text[]  NOT NULL DEFAULT '{}'", "labels text    NOT NULL DEFAULT ''",
		"total  integer NOT NULL DEFAULT 0", "total  numeric(12,2) NOT NULL DEFAULT 0",
	).Replace(v1)
	db = migrate(t, ctx, map[string]string{"table/" + table + ".ddl": v2})

	// jsonb[] -> jsonb keeps all elements
	typ, def = columnType(t, ctx, db, table, "notes")
	assert.Equal(t, "jsonb", typ)
	assert.Equal(t, "'[]'::jsonb", def)
	res, err := db.Conn.SelectToMap(ctx, "SELECT notes::text AS notes FROM "+table+" WHERE id = 1")
	require.NoError(t, err)
	assert.JSONEq(t, `[{"a": 1}, {"b": 2}]`, res["notes"].(string))

	// text[] -> text is refused, the column keeps its type and data
	typ, _ = columnType(t, ctx, db, table, "labels")
	assert.Equal(t, "text[]", typ)

	// a type change keeps the default
	typ, def = columnType(t, ctx, db, table, "total")
	assert.Equal(t, "numeric(12,2)", typ)
	assert.Equal(t, "0", def)
}

func TestMigrate_enumValues(t *testing.T) {
	ctx := context.Background()
	const typ = "it_migrate_status"
	exec(t, ctx, "DROP TYPE IF EXISTS "+typ)
	t.Cleanup(func() { exec(t, context.Background(), "DROP TYPE IF EXISTS "+typ) })

	migrate(t, ctx, map[string]string{"types/" + typ + ".ddl": "CREATE TYPE " + typ + " AS ENUM ('new', 'paid');"})
	db := migrate(t, ctx, map[string]string{
		"types/" + typ + ".ddl": "CREATE TYPE " + typ + " AS ENUM ('draft', 'new', 'checked', 'paid', 'shipped');",
	})

	res, err := db.Conn.SelectToMap(ctx, "SELECT enum_range(null::"+typ+")::text AS r")
	require.NoError(t, err)
	assert.Equal(t, "{draft,new,checked,paid,shipped}", res["r"])
}
