// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dbEngine_test

import (
	"fmt"
	"strings"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

// usersTable is an in-memory table description, so the examples need no database.
// With a real connection the same Table comes from db.Tables["users"].
func usersTable() dbEngine.Table {
	return dbEngine.NewTableString("users", "registered users",
		[]dbEngine.Column{
			dbEngine.NewNumberColumn("id", "primary key", true),
			dbEngine.NewStringColumn("name", "user name", true),
			dbEngine.NewStringColumn("email", "login", true),
			dbEngine.NewNumberColumn("age", "", false),
		}, nil, nil)
}

// show prints sql with collapsed whitespace and its arguments.
func show(sql string, err error, args []any) {
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(strings.Join(strings.Fields(sql), " "), args)
}

// Build a SELECT with chosen columns, a filter, ordering and paging.
func ExampleNewSQLBuilder_select() {
	b, err := dbEngine.NewSQLBuilder(usersTable(),
		dbEngine.ColumnsForSelect("id", "name"),
		dbEngine.WhereForSelect("email"),
		dbEngine.ArgsForSelect("ann@example.com"),
		dbEngine.OrderBy("name desc"),
		dbEngine.Offset(20),
		dbEngine.FetchOnlyRows(10),
	)
	if err != nil {
		fmt.Println(err)
		return
	}

	sql, err := b.SelectSql()
	show(sql, err, b.Args)
	// Output:
	// SELECT id,name FROM users WHERE email=$1 order by name desc offset 20 fetch first 10 rows only [ann@example.com]
}

// A leading operator in a Where column changes the comparison;
// slices become = ANY($n) and nil becomes IS NULL.
func ExampleWhere_operators() {
	table := usersTable()
	for _, opts := range [][]dbEngine.BuildSqlOptions{
		{dbEngine.Where(">=age", "<age"), dbEngine.Args(18, 65)},
		{dbEngine.Where("~name"), dbEngine.Args("^An")},
		{dbEngine.Where("$email"), dbEngine.Args("@example.com")},
		{dbEngine.Where("id"), dbEngine.Args([]int{1, 2, 3})},
		{dbEngine.Where("age"), dbEngine.Args(nil)},
	} {
		b, err := dbEngine.NewSQLBuilder(table, append(opts, dbEngine.ColumnsForSelect("id"))...)
		if err != nil {
			fmt.Println(err)
			continue
		}

		sql, err := b.SelectSql()
		show(sql, err, b.Args)
	}
	// Output:
	// SELECT id FROM users WHERE age >= $1 AND age < $2 [18 65]
	// SELECT id FROM users WHERE name ~ $1 [^An]
	// SELECT id FROM users WHERE email ~ concat('.*', $1, '$') [@example.com]
	// SELECT id FROM users WHERE id=ANY($1) [[1 2 3]]
	// SELECT id FROM users WHERE age is null []
}

// A condition with %s is a template: %s becomes the placeholder of its argument,
// and %[1]s repeats it. Column names inside are still checked.
func ExampleWhere_template() {
	b, err := dbEngine.NewSQLBuilder(usersTable(),
		dbEngine.ColumnsForSelect("id"),
		dbEngine.Where("(age >= %s OR name = %[1]s)", "email"),
		dbEngine.Args(18, "ann@example.com"),
	)
	if err != nil {
		fmt.Println(err)
		return
	}

	sql, err := b.SelectSql()
	show(sql, err, b.Args)
	// Output:
	// SELECT id FROM users WHERE (age >= $1 OR name = $1) AND email=$2 [18 ann@example.com]
}

// String arguments "is null" and "is not null" are written into the SQL instead of a placeholder.
func ExampleWhere_isNull() {
	b, _ := dbEngine.NewSQLBuilder(usersTable(),
		dbEngine.ColumnsForSelect("id"),
		dbEngine.Where("age", "id"),
		dbEngine.Args("is not null", 7),
	)

	sql, err := b.SelectSql()
	show(sql, err, b.Args)
	// Output:
	// SELECT id FROM users WHERE age is not null AND id=$1 [7]
}

// Where checks column names against the table before any SQL is sent.
func ExampleWhere_unknownColumn() {
	_, err := dbEngine.NewSQLBuilder(usersTable(), dbEngine.Where("password"))
	fmt.Println(err)
	// Output:
	// setOption: Not field `password` for table `users` in schema
}

func ExampleSQLBuilder_InsertSql() {
	b, _ := dbEngine.NewSQLBuilder(usersTable(),
		dbEngine.Columns("name", "email"),
		dbEngine.Values("Ann", "ann@example.com"),
	)

	sql, err := b.InsertSql()
	show(sql, err, b.Args)
	// Output:
	// INSERT INTO users(name,email) VALUES ($1,$2) [Ann ann@example.com]
}

// Values are bound to Columns first and to the Where columns after them.
func ExampleSQLBuilder_UpdateSql() {
	b, _ := dbEngine.NewSQLBuilder(usersTable(),
		dbEngine.Columns("name", "age"),
		dbEngine.Where("id"),
		dbEngine.Values("Bob", 42, 7),
	)

	sql, err := b.UpdateSql()
	show(sql, err, b.Args)
	// Output:
	// UPDATE users SET name=$1, age=$2 WHERE id=$3 [Bob 42 7]
}

func ExampleSQLBuilder_UpsertSql() {
	b, _ := dbEngine.NewSQLBuilder(usersTable(),
		dbEngine.Columns("id", "name"),
		dbEngine.Values(7, "Bob"),
		dbEngine.InsertOnConflict("id"),
	)

	sql, err := b.UpsertSql()
	show(sql, err, b.Args)
	// Output:
	// INSERT INTO users(id,name) VALUES ($1,$2) ON CONFLICT (id) DO UPDATE SET name=EXCLUDED.name [7 Bob]
}

func ExampleInsertOnConflictDoNothing() {
	b, _ := dbEngine.NewSQLBuilder(usersTable(),
		dbEngine.Columns("name", "email"),
		dbEngine.Values("Ann", "ann@example.com"),
		dbEngine.InsertOnConflictDoNothing(),
	)

	sql, err := b.InsertSql()
	show(sql, err, b.Args)
	// Output:
	// INSERT INTO users(name,email) VALUES ($1,$2) ON CONFLICT DO NOTHING [Ann ann@example.com]
}

func ExampleSQLBuilder_DeleteSql() {
	b, _ := dbEngine.NewSQLBuilder(usersTable(),
		dbEngine.Where("<age"),
		dbEngine.Args(18),
	)

	sql, err := b.DeleteSql()
	show(sql, err, b.Args)
	// Output:
	// DELETE FROM users WHERE age < $1 [18]
}
