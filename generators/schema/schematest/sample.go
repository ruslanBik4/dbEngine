// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package schematest provides a sample schema for tests of the code generators.
package schematest

import "github.com/ruslanBik4/dbEngine/generators/schema"

// Sample returns a schema with a table that has an auto increment key and a
// unique email, a table with a composite key, a table without a key and a view.
func Sample(driver string) *schema.Schema {
	id := schema.Column{Name: "id", DBType: "bigint", Type: schema.Int64, Primary: true, AutoIncrement: true}
	email := schema.Column{Name: "email", DBType: "varchar(100)", Type: schema.Text, Length: 100}
	users := schema.Table{
		Name:    "users",
		Comment: "registered users",
		Columns: []schema.Column{
			id,
			{Name: "name", DBType: "varchar(100)", Type: schema.Text, Length: 100, Comment: "full name"},
			email,
			{Name: "active", DBType: "boolean", Type: schema.Bool},
			{Name: "score", DBType: "decimal(10,2)", Type: schema.Decimal, Nullable: true, Precision: 10, Scale: 2},
			{Name: "avatar", DBType: "blob", Type: schema.Bytes, Nullable: true},
			{Name: "born", DBType: "date", Type: schema.Date, Nullable: true},
			{Name: "created_at", DBType: "timestamp", Type: schema.Timestamp},
			{Name: "type", DBType: "varchar(10)", Type: schema.Text, Length: 10, Nullable: true},
		},
		Primary:  []schema.Column{id},
		Conflict: []schema.Column{email},
	}
	users.AutoIncrement = &users.Columns[0]

	a := schema.Column{Name: "a", DBType: "int", Type: schema.Int32, Primary: true}
	b := schema.Column{Name: "b", DBType: "varchar(10)", Type: schema.Text, Primary: true, Length: 10}
	pair := schema.Table{
		Name:     "pair",
		Columns:  []schema.Column{a, b, {Name: "note", DBType: "text", Type: schema.Text, Nullable: true}},
		Primary:  []schema.Column{a, b},
		Conflict: []schema.Column{a, b},
	}

	log := schema.Table{Name: "log", Columns: []schema.Column{
		{Name: "msg", DBType: "text", Type: schema.Text},
		{Name: "at", DBType: "timestamp", Type: schema.Timestamp, Nullable: true},
	}}

	view := schema.Table{Name: "active_users", View: true, Columns: []schema.Column{id, users.Columns[1]}}

	return &schema.Schema{Driver: driver, Database: "shop", Tables: []schema.Table{view, log, pair, users}}
}
