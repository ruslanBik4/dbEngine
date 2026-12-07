// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package csharp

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
	for driver, insert := range map[string]string{
		schema.Postgres: `RETURNING id";`,
		schema.MySQL:    `; SELECT LAST_INSERT_ID()";`,
		schema.SQLite:   `RETURNING id";`,
		schema.Oracle:   `RETURNING id INTO :NewId";`,
	} {
		dir := t.TempDir()
		require.NoError(t, Generate(schematest.Sample(driver), Options{Dst: dir, Namespace: "shop.data"}))

		src, err := os.ReadFile(filepath.Join(dir, "Users.cs"))
		require.NoError(t, err)
		s := string(src)
		assert.Contains(t, s, "namespace Shop.Data;")
		assert.Contains(t, s, "public sealed class Users")
		assert.Contains(t, s, `public string? Type { get; set; }`)
		assert.Contains(t, s, "public Task<Users?> FindAsync(long id, IDbTransaction? tx = null)")
		assert.Contains(t, s, insert, driver)
		assert.Contains(t, s, "UpsertAsync")

		view, err := os.ReadFile(filepath.Join(dir, "ActiveUsers.cs"))
		require.NoError(t, err)
		assert.NotContains(t, string(view), "InsertAsync")

		pair, err := os.ReadFile(filepath.Join(dir, "Pair.cs"))
		require.NoError(t, err)
		assert.Contains(t, string(pair), "DeleteAsync(int a, string b, IDbTransaction? tx = null)")
	}
}
