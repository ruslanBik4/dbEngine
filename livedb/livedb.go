// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package livedb reads the schema of a live PostgreSQL, MySQL/MariaDB, SQLite
// or Oracle database for the code generators. It links all four drivers, so
// programs that only work with DDL or designs do not need it.
package livedb

import (
	"context"
	"fmt"
	"strings"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/mysql"
	"github.com/ruslanBik4/dbEngine/dbEngine/oracle"
	"github.com/ruslanBik4/dbEngine/dbEngine/psql"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqlite"
	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// DriverOf tells the database of a URL: postgres, mysql, sqlite, oracle, or "".
func DriverOf(url string) string {
	low := strings.ToLower(strings.TrimSpace(url))
	switch {
	case strings.HasPrefix(low, "postgres://"), strings.HasPrefix(low, "postgresql://"):
		return schema.Postgres
	case strings.HasPrefix(low, "mysql://"), strings.HasPrefix(low, "mariadb://"), strings.Contains(low, "@tcp("):
		return schema.MySQL
	case strings.HasPrefix(low, "oracle://"):
		return schema.Oracle
	case strings.HasPrefix(low, "file:"), strings.HasPrefix(low, "sqlite:"),
		strings.HasSuffix(low, ".db"), strings.HasSuffix(low, ".sqlite"), strings.HasSuffix(low, ".sqlite3"):
		return schema.SQLite
	}
	return ""
}

// ReadSchema connects to the database at url and reads its tables. driver is
// postgres, mysql, sqlite or oracle; empty takes it from the URL.
func ReadSchema(ctx context.Context, driver, url string) (*schema.Schema, error) {
	if driver == "" {
		if driver = DriverOf(url); driver == "" {
			return nil, fmt.Errorf("cannot tell the database of this URL: start it with postgres://, mysql://, oracle:// or file:")
		}
	}
	var conn dbEngine.Connection
	switch driver {
	case schema.Postgres:
		conn = psql.NewConn(nil, nil, nil)
	case schema.MySQL:
		conn = mysql.NewConn()
	case schema.SQLite:
		conn = sqlite.NewConn()
	case schema.Oracle:
		conn = oracle.NewConn()
	default:
		return nil, fmt.Errorf("unknown database %q", driver)
	}
	cfg := dbEngine.CfgDB{Url: url, GetSchema: &struct{}{}}
	db, err := dbEngine.NewDB(context.WithValue(ctx, dbEngine.DB_SETTING, cfg), conn)
	if err != nil {
		return nil, err
	}
	if closer, ok := conn.(interface{ Close() }); ok {
		defer closer.Close()
	}

	return schema.FromDB(ctx, db, driver)
}

// Redact hides the password of a URL in messages.
func Redact(url string) string {
	at := strings.LastIndex(url, "@")
	scheme := strings.Index(url, "://")
	if at < 0 || scheme < 0 || at < scheme {
		return url
	}
	if user, _, ok := strings.Cut(url[scheme+3:at], ":"); ok {
		return url[:scheme+3] + user + ":***" + url[at:]
	}
	return url
}
