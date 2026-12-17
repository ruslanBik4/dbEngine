// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const dbml = "Table customers {\n  id int [pk, increment]\n  email varchar(80) [unique]\n}\n" +
	"Table orders {\n  id int [pk, increment]\n  customer_id int [ref: > customers.id]\n}"

func TestPreviewAndGenerate(t *testing.T) {
	a := NewApp()
	p, err := a.Preview(Input{Source: "design", Text: dbml, Database: "mysql"})
	if err != nil || !strings.Contains(p.DDL, "AUTO_INCREMENT") || len(p.Tables) != 2 {
		t.Fatalf("preview: %v %+v", err, p)
	}
	r, err := a.Generate(Input{Source: "design", Text: dbml, Database: "sqlite", Language: "rust"})
	if err != nil || len(r.Code.Files) == 0 || r.Code.DDL == "" || len(r.Preview.Tables) != 2 {
		t.Fatalf("generate: %v %+v", err, r)
	}
	r, err = a.Generate(Input{Source: "ddl", Text: "CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT)", Database: "sqlite", Language: "csharp", Package: "Shop.Db"})
	if err != nil || r.Code.DDL != "" || r.Preview.DDL != "" {
		t.Fatalf("generate from ddl: %v %+v", err, r)
	}
	r, err = a.Generate(Input{Source: "design", Text: dbml, Database: "postgres", Language: "connect"})
	if err != nil || r.Code.Language != "proto" || r.Code.Transport != "connect" {
		t.Fatalf("generate proto: %v %+v", err, r)
	}
	for _, in := range []Input{
		{Source: "url"},
		{Source: "url", URL: "http://nowhere"},
		{Source: "design", Text: "Table a {\n id int [ref: > b.id]\n}"},
		{Source: "nope"},
		{Source: "design", Text: dbml, Language: "cobol"},
	} {
		if _, err := a.Generate(in); err == nil {
			t.Errorf("%+v: no error", in)
		}
	}
}

func TestReadFileAndWrite(t *testing.T) {
	dir := t.TempDir()
	for name, want := range map[string]string{"shop.dbml": "design/dbml", "er.md": "design/mermaid", "schema.sql": "ddl/"} {
		text := dbml
		if name == "er.md" {
			text = "# ER\n```mermaid\nerDiagram\n  A ||--o{ B : x\n```"
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		o, err := readFile(path)
		if err != nil || o.Source+"/"+o.Format != want {
			t.Errorf("%s: %v %s/%s", name, err, o.Source, o.Format)
		}
	}
	out := filepath.Join(dir, "out")
	if err := writeAll(out, map[string]string{"a/b.py": "x", "schema.sql": "y"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "a", "b.py")); string(b) != "x" {
		t.Error("a/b.py not written")
	}
	if err := writeAll(out, map[string]string{"../evil.txt": "x"}); err == nil {
		t.Error("a path out of the folder must be refused")
	}
}
