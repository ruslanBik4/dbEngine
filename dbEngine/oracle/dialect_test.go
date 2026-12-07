// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package oracle_test

import (
	"fmt"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/oracle"
)

// table is an in-memory users table that speaks the oracle dialect.
type table struct{ *dbEngine.TableString }

func (table) Dialect() dbEngine.Dialect { return oracle.Dialect }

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
		fmt.Println(oracle.Dialect.Rebind(sql, b.Args))
	}

	b, _ := dbEngine.NewSQLBuilder(users(), dbEngine.Columns("name", "email"), dbEngine.Values("Ann", "a@b.c"))
	sql, _ := b.UpsertSql()
	fmt.Println(sql)
	// Output:
	// SELECT id FROM users WHERE id IN (:1, :2) AND REGEXP_LIKE(name, :3) order by name OFFSET 20 ROWS FETCH NEXT 10 ROWS ONLY [1 2 ^An]
	// SELECT id FROM users WHERE (age >= :1 OR age = :2) AND REGEXP_LIKE(email, ('.*' || :3 || '$')) [18 18 org]
	// MERGE INTO users t USING (SELECT $1 AS name, $2 AS email FROM dual) s ON (t.email = s.email) WHEN MATCHED THEN UPDATE SET t.name = s.name WHEN NOT MATCHED THEN INSERT (name, email) VALUES (s.name, s.email)
}
