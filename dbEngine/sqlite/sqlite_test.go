// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sqlite_test

import (
	"path/filepath"
	"testing"

	"github.com/ruslanBik4/dbEngine/dbEngine/sqldb/sqldbtest"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqlite"
)

// SQLite needs no server, so this test always runs.
func TestSQLite(t *testing.T) {
	for name, url := range map[string]string{
		"file":   "file:" + filepath.Join(t.TempDir(), "test.db"),
		"memory": "file:it_memory?mode=memory&cache=shared",
	} {
		t.Run(name, func(t *testing.T) {
			sqldbtest.Run(t, sqldbtest.Setup{
				URL:  url,
				Conn: sqlite.NewConn,
				Create: []string{
					`CREATE TABLE it_users (
						id    INTEGER PRIMARY KEY,
						name  VARCHAR(100) NOT NULL,
						email VARCHAR(100) NOT NULL,
						age   INTEGER,
						born  DATE
					)`,
					`CREATE UNIQUE INDEX it_users_email ON it_users (email)`,
				},
				Drop: "DROP TABLE IF EXISTS it_users",
			})
		})
	}
}
