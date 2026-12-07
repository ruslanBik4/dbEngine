// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package kotlin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ruslanBik4/dbEngine/generators/schema"
	"github.com/ruslanBik4/dbEngine/generators/schema/schematest"
)

func TestGenerate(t *testing.T) {
	for _, driver := range []string{schema.Postgres, schema.MySQL, schema.SQLite, schema.Oracle} {
		dir := t.TempDir()
		require.NoError(t, Generate(schematest.Sample(driver), Options{Dst: dir, Package: "shop.db"}))

		src, err := os.ReadFile(filepath.Join(dir, "Users.kt"))
		require.NoError(t, err)
		s := string(src)
		assert.Contains(t, s, "package shop.db")
		assert.Contains(t, s, "public data class Users(")
		assert.Contains(t, s, "public fun find(id: Long): Users?")

		switch driver {
		case schema.Oracle:
			assert.Contains(t, s, `Table("USERS")`)
			assert.Contains(t, s, `long("ID").databaseGenerated()`)
			assert.Contains(t, s, `prepareStatement(INSERT_SQL, arrayOf("ID"))`)
		case schema.MySQL:
			assert.Contains(t, s, "UsersTable.upsert() {", "MySQL upsert has no conflict keys")
		default:
			assert.Contains(t, s, `long("id").autoIncrement()`)
			assert.Contains(t, s, "UsersTable.upsert(UsersTable.email) {")
		}
	}
}
