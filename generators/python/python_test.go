// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package python

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ruslanBik4/dbEngine/generators/schema"
	"github.com/ruslanBik4/dbEngine/generators/schema/schematest"
)

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)

	return string(b)
}

func TestGenerate(t *testing.T) {
	for driver, want := range map[string]struct{ param, insert, style string }{
		schema.Postgres: {`%(p_id)s`, `key = int(cur.fetchone()[0])`, `PARAMSTYLE = "pyformat"`},
		schema.MySQL:    {`%(p_id)s`, `key = int(cur.lastrowid)`, `PARAMSTYLE = "pyformat"`},
		schema.SQLite:   {`:p_id`, `key = int(cur.fetchone()[0])`, `PARAMSTYLE = "named"`},
		schema.Oracle:   {`:p_id`, `new_id = cur.var(int)`, `PARAMSTYLE = "named"`},
	} {
		dir := t.TempDir()
		require.NoError(t, Generate(schematest.Sample(driver), Options{Dst: dir}), driver)

		users := read(t, dir, "users.py")
		assert.Contains(t, users, "class Users:", driver)
		assert.Contains(t, users, "id: int | None = None", driver)
		assert.Contains(t, users, "type_: str | None = None", driver) // keyword column
		assert.Contains(t, users, "def find(self, id: int) -> Users | None:", driver)
		assert.Contains(t, users, want.param, driver)
		assert.Contains(t, users, want.insert, driver)
		assert.Contains(t, users, "def upsert(self, row: Users) -> int:", driver)

		view := read(t, dir, "active_users.py")
		assert.NotContains(t, view, "def insert", driver)
		assert.Contains(t, view, "def select_all", driver)

		pair := read(t, dir, "pair.py")
		assert.Contains(t, pair, "def delete(self, a: int, b: str) -> int:", driver)

		assert.Contains(t, read(t, dir, "_dbengine.py"), want.style, driver)
		init := read(t, dir, "__init__.py")
		assert.Contains(t, init, "from .users import Users, UsersRepository", driver)
		assert.Contains(t, init, `"UsersRepository",`, driver)
	}
}

func TestParams(t *testing.T) {
	assert.Equal(t, "SELECT 1 %% 2 WHERE a = %(p_a)s", params(schema.Postgres, "SELECT 1 % 2 WHERE a = \x00p_a\x00"))
	assert.Equal(t, "WHERE a = :p_a", params(schema.Oracle, "WHERE a = \x00p_a\x00"))
}

func TestPyString(t *testing.T) {
	short := pyString(`SELECT "a"`)
	assert.Equal(t, `"SELECT \"a\""`, short)

	long := pyString(strings.Repeat("column_name, ", 20))
	assert.True(t, strings.HasPrefix(long, "(\n"), long)
	for _, line := range strings.Split(long, "\n") {
		assert.LessOrEqual(t, len(line), 88, line)
	}
}
