// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package design

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

var update = flag.Bool("update", false, "rewrite testdata/golden")

func load(t *testing.T, name string) *Model {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(Detect(name, string(src)), string(src))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return m
}

// TestGolden compares the DDL of every design with testdata/golden and reads it back with schema.FromDDL.
func TestGolden(t *testing.T) {
	for _, name := range []string{"shop.dbml", "shop.mmd", "shop.prisma", "shop.d2", "edge.dbml",
		"shop.drawio", "shop.puml", "shop.openapi.yaml"} {
		m := load(t, name)
		for _, driver := range Drivers {
			t.Run(name+"/"+driver, func(t *testing.T) {
				ddl, err := m.DDL(driver)
				if err != nil {
					t.Fatal(err)
				}
				golden := filepath.Join("testdata", "golden", name+"."+driver+".sql")
				if *update {
					if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(golden, []byte(ddl), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				want, err := os.ReadFile(golden)
				if err != nil {
					t.Fatalf("%v: run go test -update", err)
				}
				// spaces and line breaks do not count: an IDE may reformat the golden files
				if strings.Join(strings.Fields(ddl), "") != strings.Join(strings.Fields(string(want)), "") {
					t.Errorf("DDL differs from %s:\n%s", golden, ddl)
				}

				s, err := schema.FromDDL(ddl, driver, "design")
				if err != nil {
					t.Fatalf("FromDDL: %v", err)
				}
				if len(s.Tables) != len(m.Tables) {
					t.Errorf("FromDDL read %d tables, the design has %d", len(s.Tables), len(m.Tables))
				}
				for _, table := range s.Tables {
					if dt := m.Table(table.Name); dt != nil && len(table.Primary) != len(dt.PrimaryKey()) {
						t.Errorf("%s: %d primary key columns, want %d", table.Name, len(table.Primary), len(dt.PrimaryKey()))
					}
				}
			})
		}
	}
}

// TestSameDesign checks that the four formats of the shop give the same tables and keys.
func TestSameDesign(t *testing.T) {
	d2 := load(t, "shop.d2")
	for _, name := range []string{"shop.dbml", "shop.mmd", "shop.prisma"} {
		m := load(t, name)
		for _, want := range d2.Tables {
			got := m.Table(want.Name)
			if got == nil {
				t.Errorf("%s: no table %s", name, want.Name)
				continue
			}
			if strings.Join(got.PrimaryKey(), ",") != strings.Join(want.PrimaryKey(), ",") {
				t.Errorf("%s: %s primary key %v, want %v", name, want.Name, got.PrimaryKey(), want.PrimaryKey())
			}
		}
		for _, want := range d2.Refs {
			found := false
			for _, r := range m.Refs {
				found = found || r.Table == want.Table && r.RefTable == want.RefTable &&
					strings.Join(r.Columns, ",") == strings.Join(want.Columns, ",")
			}
			if !found {
				t.Errorf("%s: no reference %s%v -> %s", name, want.Table, want.Columns, want.RefTable)
			}
		}
	}
}

func TestDetect(t *testing.T) {
	for _, tc := range []struct{ file, src, want string }{
		{"a.dbml", "", DBML},
		{"a.mmd", "", Mermaid},
		{"a.prisma", "", Prisma},
		{"a.d2", "", D2},
		{"README.md", "text\n```mermaid\nerDiagram\n  A ||--o{ B : x\n```", Mermaid},
		{"schema", "model User {\n id Int @id\n}", Prisma},
		{"schema", "Table users {\n id int\n}", DBML},
		{"schema", "users: {shape: sql_table}", D2},
		{"schema", "SELECT 1", ""},
	} {
		if got := Detect(tc.file, tc.src); got != tc.want {
			t.Errorf("Detect(%s, %q) = %q, want %q", tc.file, tc.src, got, tc.want)
		}
	}
}

func TestDriver(t *testing.T) {
	for in, want := range map[string]string{"PostgreSQL": schema.Postgres, "postgresql": schema.Postgres,
		"MySQL": schema.MySQL, "MariaDB": schema.MySQL, "sqlite": schema.SQLite, "Oracle": schema.Oracle, "mongodb": ""} {
		if got := Driver(in); got != want {
			t.Errorf("Driver(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestErrors(t *testing.T) {
	for _, tc := range []struct{ format, src, err string }{
		{"xml", "", "unknown design format"},
		{DBML, "", "no tables"},
		{DBML, "Table a {\n id int\n}\nTable a {\n id int\n}", "declared twice"},
		{DBML, "Table a {\n id int\n id text\n}", "column id is declared twice"},
		{DBML, "Table a {\n id int [ref: > b.id]\n}", "unknown table"},
		{DBML, "Table a {\n id int\n}\nTable b {\n id int\n}\nRef: a.x > b.id", "unknown column"},
		{DBML, "Table a {\n id int [pk\n}", "unclosed ["},
		{DBML, "Table a {\n id\n}", "no type"},
		{Mermaid, "flowchart LR", "erDiagram"},
		{Mermaid, "erDiagram\n  A {\n    int\n  }", "cannot read attribute"},
		{Mermaid, "erDiagram\n  A ||--o{ B : x\n  A {\n int a PK\n int b PK\n }", "primary key columns"},
		{Prisma, "model A {\n id Int @id @default(\n}", "unclosed ("},
		{D2, "a: {shape: rectangle}", "no sql_table"},
		{D2, "a: {shape: sql_table; id: int}\nb: {shape: sql_table; a_id: int}\nb -> a", "connect columns"},
	} {
		_, err := Parse(tc.format, tc.src)
		if err == nil || !strings.Contains(err.Error(), tc.err) {
			t.Errorf("Parse(%s, %q) = %v, want an error with %q", tc.format, tc.src, err, tc.err)
		}
	}

	m, err := Parse(DBML, "Table "+strings.Repeat("x", 70)+" {\n id int\n}")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.DDL(schema.Postgres); err == nil || !strings.Contains(err.Error(), "allows 63") {
		t.Errorf("a 70-byte name on PostgreSQL: %v", err)
	}
	if _, err := m.DDL(schema.Oracle); err != nil {
		t.Errorf("a 70-byte name on Oracle: %v", err)
	}
	if _, err := m.DDL("db2"); err == nil {
		t.Error("an unknown driver must fail")
	}
}

func TestMigrationFiles(t *testing.T) {
	files, err := load(t, "edge.dbml").MigrationFiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"table/user.ddl", "table/team.ddl", "table/membership.ddl"} {
		if !strings.HasPrefix(files[name], "CREATE TABLE") {
			t.Errorf("%s: %q", name, files[name])
		}
	}
	// the reference that closes the cycle user -> team -> user follows the table it references
	if !strings.Contains(files["table/user.ddl"], "ALTER TABLE team ADD CONSTRAINT team_lead_id_fkey") {
		t.Errorf("table/user.ddl:\n%s", files["table/user.ddl"])
	}
	files, _ = load(t, "shop.dbml").MigrationFiles()
	if files["types/order_status.ddl"] != "CREATE TYPE order_status AS ENUM ('new', 'paid', 'shipped', 'cancelled');\n" {
		t.Errorf("types/order_status.ddl: %q", files["types/order_status.ddl"])
	}
}

func TestDBMLDetails(t *testing.T) {
	m := load(t, "edge.dbml")
	if m.Database != "MySQL" {
		t.Errorf("database %q", m.Database)
	}
	user := m.Table("user")
	if user == nil || user.Column("created_at") == nil || user.Column("created_by") == nil {
		t.Fatal("the columns of TablePartial audited are not in user")
	}
	if d := user.Column("uid").Default; d == nil || d.Kind != DefaultUUID {
		t.Errorf("uid default %+v", d)
	}
	if d := user.Column("ratio").Default; d == nil || d.Value != "-1.5" {
		t.Errorf("ratio default %+v", d)
	}
	if n := m.Table("membership").Note; n != "Who is in which team" {
		t.Errorf("membership note %q", n)
	}
	shop := load(t, "shop.dbml")
	if n := shop.Table("orders").Column("note").Note; n != "Free text\nfrom the buyer" {
		t.Errorf("multi-line note %q", n)
	}
	if shop.Table("products_categories") == nil {
		t.Error("products <> categories must make a junction table")
	}
}

// TestDBMLOneLineIndexes reads an indexes block written on one line.
func TestDBMLOneLineIndexes(t *testing.T) {
	m, err := Parse("dbml", "Table a {\n id int [pk]\n s int\n indexes { (id, s) [unique] }\n}\nTable b {\n id int [pk]\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Tables) != 2 || len(m.Tables[0].Indexes) != 1 {
		t.Fatalf("got %d tables, first with indexes %v", len(m.Tables), m.Tables[0].Indexes)
	}
	if ix := m.Tables[0].Indexes[0]; !ix.Unique || strings.Join(ix.Columns, ",") != "id,s" {
		t.Errorf("index: %+v", ix)
	}
}

// TestDBMLSameRefTwice: a reference both inline and as Ref: is one foreign key.
func TestDBMLSameRefTwice(t *testing.T) {
	const tables = "Table a {\n id int [pk]\n}\nTable b {\n id int [pk]\n a_id int [ref: > a.id]\n}\n"
	for _, ref := range []string{"Ref: b.a_id > a.id [delete: cascade]", "Ref: a.id < b.a_id [delete: cascade]"} {
		for _, src := range []string{tables + ref + "\n", ref + "\n" + tables} {
			m, err := Parse("dbml", src)
			if err != nil {
				t.Fatal(err)
			}
			if len(m.Refs) != 1 || !strings.EqualFold(m.Refs[0].OnDelete, "cascade") {
				t.Errorf("%s: got %d refs, want one with ON DELETE CASCADE", ref, len(m.Refs))
			}
		}
	}
}

// TestPluginSkillExamples: the DBML examples the plugins teach must work on every database.
func TestPluginSkillExamples(t *testing.T) {
	files, err := filepath.Glob("../../plugins/*/skills/database-design/SKILL.md")
	if err != nil || len(files) == 0 {
		t.Fatalf("no skills found: %v", err)
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		_, rest, ok := strings.Cut(string(text), "```dbml\n")
		src, _, closed := strings.Cut(rest, "```")
		if !ok || !closed {
			t.Errorf("%s: no dbml example", file)
			continue
		}
		m, err := Parse("dbml", src)
		if err != nil {
			t.Errorf("%s: %v", file, err)
			continue
		}
		if len(m.Refs) != 1 {
			t.Errorf("%s: %d references, want 1", file, len(m.Refs))
		}
		for _, driver := range Drivers {
			if _, err := m.DDL(driver); err != nil {
				t.Errorf("%s: %s: %v", file, driver, err)
			}
		}
	}
}

func TestMermaidInference(t *testing.T) {
	m := load(t, "shop.mmd")
	want := map[string]string{
		"orders.user_id":         "users.id",
		"order_items.order_id":   "orders.id",
		"order_items.product_id": "products.id",
		"products.category_id":   "categories.id",
		"profiles.user_id":       "users.id",
	}
	for _, r := range m.Refs {
		key := r.Table + "." + r.Columns[0]
		if to, ok := want[key]; ok {
			if got := r.RefTable + "." + r.RefColumns[0]; got != to {
				t.Errorf("%s -> %s, want %s", key, got, to)
			}
			delete(want, key)
		}
	}
	for key, to := range want {
		t.Errorf("no reference %s -> %s", key, to)
	}
	if c := m.Table("profiles").Column("user_id"); c == nil || !c.Unique || !c.NotNull {
		t.Errorf("profiles.user_id of a one-to-one relationship: %+v", c)
	}
	if c := m.Table("users").Column("id"); !c.Increment {
		t.Error("users.id must be auto-increment")
	}
	if m.Table("products_tags") == nil {
		t.Error("products }o--o{ tags must make a junction table")
	}
}

func TestPrismaDetails(t *testing.T) {
	m := load(t, "shop.prisma")
	if m.Database != schema.Postgres {
		t.Errorf("database %q", m.Database)
	}
	users := m.Table("users")
	if users == nil || users.Column("is_admin") == nil || users.Note != "People who buy" {
		t.Fatalf("@@map, @map or /// note is lost: %+v", users)
	}
	if c := users.Column("created_at"); c.Type != "timestamptz" {
		t.Errorf("@db.Timestamptz(6) gave %q", c.Type)
	}
	if c := m.Table("orders").Column("status"); c.Type != "order_status" || c.Default.Value != "new" {
		t.Errorf("enum column %+v %+v", c, c.Default)
	}
	if pk := m.Table("order_items").PrimaryKey(); strings.Join(pk, ",") != "order_id,product_id" {
		t.Errorf("@@id gave %v", pk)
	}
	if m.Table("labels_products") == nil {
		t.Error("an implicit many-to-many relation must make a junction table")
	}
	for _, r := range m.Refs {
		if r.Table == "products" && r.OnDelete != "set null" {
			t.Errorf("onDelete: SetNull gave %q", r.OnDelete)
		}
	}
}
