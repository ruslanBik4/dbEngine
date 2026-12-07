// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cpp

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
		schema.Postgres: "RETURNING id",
		schema.MySQL:    "Db.get_last_insert_id(",
		schema.SQLite:   "Db.get_last_insert_id(",
		schema.Oracle:   "is not returned",
	} {
		dir := t.TempDir()
		require.NoError(t, Generate(schematest.Sample(driver), Options{Dst: dir, Namespace: "shop"}))

		for _, f := range []string{"dbengine_soci.hpp", "all_tables.hpp", "users.hpp", "pair.hpp", "log.hpp", "active_users.hpp"} {
			assert.FileExists(t, filepath.Join(dir, f))
		}

		src, err := os.ReadFile(filepath.Join(dir, "users.hpp"))
		require.NoError(t, err)
		s := string(src)
		assert.Contains(t, s, "namespace shop {")
		assert.Contains(t, s, "std::optional<std::string> type;")
		assert.Contains(t, s, "std::optional<dbengine_soci::bytes> avatar;")
		assert.Contains(t, s, "inline std::optional<Users> find(soci::session& Db, std::int64_t id)")
		assert.Contains(t, s, insert, driver)
	}
}
