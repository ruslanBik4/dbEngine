// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mysql_test

import (
	"fmt"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/mysql"
)

// table is an in-memory users table that speaks the MySQL dialect.
type table struct{ *dbEngine.TableString }

func (table) Dialect() dbEngine.Dialect { return mysql.Dialect }

func users() table {
	return table{dbEngine.NewTableString("users", "", []dbEngine.Column{
		dbEngine.NewNumberColumn("id", "", true),
		dbEngine.NewStringColumn("name", "", true),
		dbEngine.NewStringColumn("email", "", true),
		dbEngine.NewNumberColumn("age", "", false),
	}, dbEngine.Indexes{{Name: "users_email", Unique: true, Columns: []string{"email"}}}, nil)}
}

func ExampleDialect() {
	for _, opts := range [][]dbEngine.BuildSqlOptions{
		{dbEngine.ColumnsForSelect("id"), dbEngine.Where("id", "~name"), dbEngine.Args([]int{1, 2}, "^An"),
			dbEngine.OrderBy("name"), dbEngine.Offset(20), dbEngine.FetchOnlyRows(10)},
		{dbEngine.ColumnsForSelect("id"), dbEngine.Where("(age >= %s OR age = %[1]s)", "$email"), dbEngine.Args(18, "org")},
	} {
		b, _ := dbEngine.NewSQLBuilder(users(), opts...)
		sql, _ := b.SelectSql()
		fmt.Println(mysql.Dialect.Rebind(sql, b.Args))
	}

	b, _ := dbEngine.NewSQLBuilder(users(), dbEngine.Columns("name", "email"), dbEngine.Values("Ann", "a@b.c"))
	sql, _ := b.UpsertSql()
	fmt.Println(sql)
	// Output:
	// SELECT id FROM users WHERE id IN (?, ?) AND name COLLATE utf8mb4_bin REGEXP ? order by name LIMIT 10 OFFSET 20 [1 2 ^An]
	// SELECT id FROM users WHERE (age >= ? OR age = ?) AND email COLLATE utf8mb4_bin REGEXP CONCAT('.*', ?, '$') [18 18 org]
	// INSERT INTO users(name,email) VALUES ($1,$2) ON DUPLICATE KEY UPDATE name=VALUES(name)
}
