// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package schema creates the tables of the example. DDL-file migrations are
// PostgreSQL only, so for SQLite the schema is applied with plain SQL.
package schema

import (
	"context"
	_ "embed"
	"strings"

	"github.com/ruslanBik4/dbEngine/dbEngine/sqlite"
)

//go:embed schema.sql
var ddl string

// Apply runs schema.sql on the database at url, statement by statement.
func Apply(ctx context.Context, url string) error {
	conn := sqlite.NewConn()
	if err := conn.InitConn(ctx, url); err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	for _, statement := range strings.Split(ddl, ";") {
		if strings.TrimSpace(stripComments(statement)) == "" {
			continue
		}
		if err := conn.ExecDDL(ctx, statement); err != nil {
			return err
		}
	}

	return nil
}

func stripComments(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "--") {
			lines[i] = ""
		}
	}

	return strings.Join(lines, "\n")
}
