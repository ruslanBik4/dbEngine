// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rust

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
	for driver, db := range map[string]string{schema.Postgres: "Postgres", schema.MySQL: "MySql", schema.SQLite: "Sqlite"} {
		dir := t.TempDir()
		require.NoError(t, Generate(schematest.Sample(driver), Options{Dst: dir}))

		mod, err := os.ReadFile(filepath.Join(dir, "mod.rs"))
		require.NoError(t, err)
		assert.Contains(t, string(mod), "pub mod users;")

		src, err := os.ReadFile(filepath.Join(dir, "users.rs"))
		require.NoError(t, err)
		s := string(src)
		assert.Contains(t, s, "use sqlx::{Executor, "+db+"};")
		assert.Contains(t, s, "#[sqlx(rename = \"type\")]\n    pub type_: Option<String>,", "keyword field")
		assert.Contains(t, s, "pub async fn find<'e, E>(db: E, id: i64)")
		if driver == schema.MySQL {
			assert.Contains(t, s, "res.last_insert_id() as i64")
		} else {
			assert.Contains(t, s, "RETURNING id")
		}
	}

	assert.ErrorIs(t, Generate(schematest.Sample(schema.Oracle), Options{Dst: t.TempDir()}), ErrOracle)
}
