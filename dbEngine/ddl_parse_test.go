// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dbEngine

import (
	"reflect"
	"testing"
)

func TestParseCreateTableExported(t *testing.T) {
	def, ok := ParseCreateTable(`CREATE TABLE IF NOT EXISTS public."Users" (
		id serial PRIMARY KEY, -- key (generated)
		"Name" text DEFAULT 'a, b',
		CONSTRAINT users_name UNIQUE ("Name")
	) PARTITION BY RANGE (id)`)
	if !ok {
		t.Fatal("not parsed")
	}
	want := &CreateTableDDL{
		Name:        "Users",
		Declared:    "Users",
		Columns:     []ColumnDDL{{Name: "id", Define: "serial PRIMARY KEY"}, {Name: `"Name"`, Define: "text DEFAULT 'a, b'"}},
		Constraints: []string{`CONSTRAINT users_name UNIQUE ("Name")`},
		Tail:        "PARTITION BY RANGE (id)",
	}
	if !reflect.DeepEqual(def, want) {
		t.Errorf("got %#v\nwant %#v", def, want)
	}

	if def, _ := ParseCreateTable("create table Orders (id int)"); def.Name != "orders" || def.Declared != "Orders" {
		t.Errorf("name %q declared %q", def.Name, def.Declared)
	}
	if _, ok := ParseCreateTable("CREATE VIEW v AS SELECT 1"); ok {
		t.Error("view parsed as a table")
	}
}

func TestSplitStatementsExported(t *testing.T) {
	got := SplitStatements("-- head\nCREATE TABLE a (s text DEFAULT ';');\n\n/* c */ CREATE FUNCTION f() AS $$ SELECT 1; $$;\n;")
	want := []string{"CREATE TABLE a (s text DEFAULT ';')", "CREATE FUNCTION f() AS $$ SELECT 1; $$"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	if got := SplitTopLevel("a int, b numeric(10, 2), c text", ','); len(got) != 3 {
		t.Errorf("SplitTopLevel: %q", got)
	}
}
