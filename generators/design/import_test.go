// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package design

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func ddlOf(t *testing.T, format, src string) string {
	t.Helper()
	m, err := Parse(format, src)
	if err != nil {
		t.Fatalf("%s: %v", format, err)
	}
	ddl, err := m.DDL("postgres")
	if err != nil {
		t.Fatal(err)
	}

	return strings.Join(strings.Fields(ddl), " ")
}

func mustContain(t *testing.T, ddl string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(ddl, p) {
			t.Errorf("no %q in\n%s", p, ddl)
		}
	}
}

// compress writes a page as draw.io does: deflate, base64 of encodeURIComponent of the XML
func compress(t *testing.T, xml string) string {
	t.Helper()
	var buf bytes.Buffer
	w, _ := flate.NewWriter(&buf, flate.BestCompression)
	_, _ = w.Write([]byte(strings.ReplaceAll(url.QueryEscape(xml), "+", "%20")))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestDrawioForms(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testdata", "shop.drawio"))
	if err != nil {
		t.Fatal(err)
	}
	plain := ddlOf(t, Drawio, string(src))
	mustContain(t, plain,
		"CREATE TABLE customers ( id serial PRIMARY KEY, email varchar(120) NOT NULL UNIQUE, full_name text );",
		"customer_id integer NOT NULL", "REFERENCES customers (id)",
		// a connector between tables: the key column is made
		"CREATE TABLE product_items", "order_id bigint NOT NULL", "REFERENCES orders (id)")

	model := regexp.MustCompile(`(?s)<mxGraphModel.*</mxGraphModel>`).FindString(string(src))
	// a bare model, as copied from Extras > Edit Diagram
	if got := ddlOf(t, Drawio, model); got != plain {
		t.Errorf("a bare mxGraphModel:\n%s\nwant\n%s", got, plain)
	}
	// a compressed page and a second page
	page2 := `<mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/>` +
		`<UserObject label="&lt;b&gt;tags&lt;/b&gt;" id="t"><mxCell style="shape=table;html=1;" vertex="1" parent="1"><mxGeometry/></mxCell></UserObject>` +
		`<mxCell id="t1" style="shape=tableRow;" vertex="1" parent="t"><mxGeometry y="30"/></mxCell>` +
		`<mxCell id="t1k" value="PK" style="shape=partialRectangle;" vertex="1" parent="t1"><mxGeometry/></mxCell>` +
		`<mxCell id="t1n" value="id" style="shape=partialRectangle;" vertex="1" parent="t1"><mxGeometry x="30"/></mxCell>` +
		`<mxCell id="t2" style="shape=tableRow;" vertex="1" parent="t"><mxGeometry y="60"/></mxCell>` +
		`<mxCell id="t2n" value="label: varchar(40) UNIQUE" style="shape=partialRectangle;" vertex="1" parent="t2"><mxGeometry x="30"/></mxCell>` +
		`</root></mxGraphModel>`
	file := `<mxfile host="app.diagrams.net"><diagram name="Page-1" id="a">` + compress(t, model) +
		`</diagram><diagram name="Tags" id="b">` + compress(t, page2) + `</diagram></mxfile>`
	got := ddlOf(t, Drawio, file)
	mustContain(t, got, strings.TrimSuffix(plain, ";"),
		"CREATE TABLE tags ( id serial PRIMARY KEY, label varchar(40) UNIQUE );")
	if Detect("", file) != Drawio || Detect("x.drawio", "") != Drawio {
		t.Errorf("detect: %q", Detect("", file))
	}

	for name, bad := range map[string]string{
		"not xml":   "<mxfile><diagram>",
		"no tables": `<mxfile><diagram><mxGraphModel><root><mxCell id="0"/></root></mxGraphModel></diagram></mxfile>`,
		"bad page":  `<mxfile><diagram>!!!not base64</diagram></mxfile>`,
	} {
		if _, err := Parse(Drawio, bad); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestPlantUMLForms(t *testing.T) {
	src := `@startuml
!define table(x) class x << (T,#FFAAAA) >>
title Blog
/' a block
   comment '/
package content {
table(authors) {
  primary_key(id) : int
  unique(email) : varchar(100)
  not_null(name) : text
}
}
class posts <<table>> {
  + id : bigint <<PK>> <<generated>>
  author_id : int <<FK>>
  title : text NOT NULL
  body : text
}
note right of posts : a note
note as N1
  a block note
end note
posts --> authors
@enduml`
	got := ddlOf(t, PlantUML, src)
	mustContain(t, got,
		"CREATE TABLE authors ( id serial PRIMARY KEY, email varchar(100) UNIQUE, name text NOT NULL );",
		"CREATE TABLE posts ( id bigserial PRIMARY KEY, author_id integer NOT NULL, title text NOT NULL, body text,",
		"FOREIGN KEY (author_id) REFERENCES authors (id)")
	if Detect("", src) != PlantUML || Detect("a.puml", "") != PlantUML {
		t.Errorf("detect: %q", Detect("", src))
	}

	if _, err := Parse(PlantUML, "@startuml\nentity a {\n id : int\n}\nwhat is this\n@enduml"); err == nil ||
		!strings.Contains(err.Error(), "line 5") {
		t.Errorf("an unknown line: %v", err)
	}
	if _, err := Parse(PlantUML, "@startuml\nentity a {\n id : int\n@enduml"); err == nil {
		t.Error("an unclosed entity: no error")
	}
	if _, err := Parse(PlantUML, "@startuml\n@enduml"); err == nil {
		t.Error("no entities: no error")
	}
}

func TestOpenAPIForms(t *testing.T) {
	// Swagger 2 in JSON
	src := `{
  "swagger": "2.0",
  "info": {"title": "pets", "version": "1"},
  "definitions": {
    "Category": {"type": "object", "properties": {"id": {"type": "integer", "format": "int64"}, "name": {"type": "string"}}},
    "Pet": {
      "type": "object",
      "required": ["name"],
      "properties": {
        "id": {"type": "integer", "format": "int64"},
        "category": {"$ref": "#/definitions/Category"},
        "name": {"type": "string", "example": "doggie"},
        "photoUrls": {"type": "array", "items": {"type": "string"}},
        "status": {"type": "string", "description": "pet status in the store", "enum": ["available", "pending", "sold"]}
      }
    }
  }
}`
	got := ddlOf(t, OpenAPI, src)
	mustContain(t, got,
		"CREATE TYPE pets_status AS ENUM ('available', 'pending', 'sold');",
		"CREATE TABLE categories ( id bigserial PRIMARY KEY, name text );",
		"CREATE TABLE pets ( id bigserial PRIMARY KEY, category_id bigint, name text NOT NULL, photo_urls text[], status pets_status,",
		"REFERENCES categories (id) ON DELETE SET NULL",
		"COMMENT ON COLUMN pets.status IS 'pet status in the store'")
	if Detect("", src) != OpenAPI {
		t.Errorf("detect: %q", Detect("", src))
	}

	// 3.1: a list of types with null; a table without id gets one
	src31 := "openapi: 3.1.0\ncomponents:\n  schemas:\n    Note:\n      type: object\n      properties:\n" +
		"        text: {type: [string, 'null']}\n        pinned: {type: boolean}\n"
	mustContain(t, ddlOf(t, OpenAPI, src31), "CREATE TABLE notes ( id serial PRIMARY KEY, text text, pinned boolean );")

	for name, bad := range map[string]string{
		"no schemas":  "openapi: 3.0.0\npaths: {}\n",
		"no objects":  "openapi: 3.0.0\ncomponents:\n  schemas:\n    Id: {type: integer}\n",
		"not yaml":    "openapi: [",
		"empty input": "",
	} {
		if _, err := Parse(OpenAPI, bad); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestNormalizeFormat(t *testing.T) {
	for in, want := range map[string]string{"DBML": DBML, "mmd": Mermaid, "draw.io": Drawio, "diagrams.net": Drawio,
		"puml": PlantUML, "swagger": OpenAPI, " openapi ": OpenAPI, "xml": ""} {
		if got := NormalizeFormat(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if _, err := Parse("xml", "x"); err == nil || !strings.Contains(err.Error(), "drawio, plantuml, openapi") {
		t.Errorf("unknown format: %v", err)
	}
}
