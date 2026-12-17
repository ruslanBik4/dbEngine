// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

const dbml = `Project shop { database_type: 'PostgreSQL' }
Table customers {
  id int [pk, increment]
  email varchar(120) [not null, unique]
}
Table orders {
  id bigint [pk, increment]
  customer_id int [not null, ref: > customers.id]
}`

func rpc(t *testing.T, s *Server, method string, params any) map[string]any {
	t.Helper()
	msg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 7, "method": method, "params": params})
	out := s.Handle(context.Background(), msg)
	var res map[string]any
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("%s: %s", method, out)
	}
	if res["id"].(float64) != 7 {
		t.Errorf("id %v", res["id"])
	}
	return res
}

func call(t *testing.T, s *Server, name string, args map[string]any) (text string, structured map[string]any, isError bool) {
	t.Helper()
	res := rpc(t, s, "tools/call", map[string]any{"name": name, "arguments": args})
	if res["error"] != nil {
		t.Fatalf("%s: %v", name, res["error"])
	}
	r := res["result"].(map[string]any)
	text = r["content"].([]any)[0].(map[string]any)["text"].(string)
	structured, _ = r["structuredContent"].(map[string]any)
	isError, _ = r["isError"].(bool)
	return text, structured, isError
}

func toolNames(t *testing.T, s *Server) []string {
	res := rpc(t, s, "tools/list", nil)
	var names []string
	for _, tl := range res["result"].(map[string]any)["tools"].([]any) {
		m := tl.(map[string]any)
		names = append(names, m["name"].(string))
		if m["inputSchema"].(map[string]any)["type"] != "object" {
			t.Errorf("%s: input schema %v", m["name"], m["inputSchema"])
		}
	}
	return names
}

func TestProtocol(t *testing.T) {
	s := New(Options{Version: "1.2.3"})
	res := rpc(t, s, "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "test", "version": "1"}})
	r := res["result"].(map[string]any)
	if r["protocolVersion"] != "2025-06-18" || r["serverInfo"].(map[string]any)["version"] != "1.2.3" {
		t.Errorf("initialize: %v", r)
	}
	if res := rpc(t, s, "initialize", map[string]any{"protocolVersion": "1999-01-01"}); res["result"].(map[string]any)["protocolVersion"] != ProtocolVersions[0] {
		t.Errorf("an unknown version must get the newest: %v", res)
	}
	if out := s.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); out != nil {
		t.Errorf("a notification got %s", out)
	}
	if res := rpc(t, s, "ping", nil); res["result"] == nil {
		t.Errorf("ping: %v", res)
	}
	if res := rpc(t, s, "no/such", nil); res["error"].(map[string]any)["code"].(float64) != codeMethodNotFound {
		t.Errorf("unknown method: %v", res)
	}
	if res := rpc(t, s, "tools/call", map[string]any{"name": "nope"}); res["error"].(map[string]any)["code"].(float64) != codeInvalidParams {
		t.Errorf("unknown tool: %v", res)
	}
	var res2 map[string]any
	_ = json.Unmarshal(s.Handle(context.Background(), []byte("{oops")), &res2)
	if res2["error"].(map[string]any)["code"].(float64) != codeParse {
		t.Errorf("parse error: %v", res2)
	}
	if got := strings.Join(toolNames(t, s), ","); got != "design_to_ddl,preview,generate_code" {
		t.Errorf("tools %s", got)
	}
	hosted := New(Options{NoGenerate: true, GenerateNote: "pay at /v1/generate"})
	if got := strings.Join(toolNames(t, hosted), ","); got != "design_to_ddl,preview" {
		t.Errorf("hosted tools %s", got)
	}
}

func TestTools(t *testing.T) {
	s := New(Options{})
	text, out, isErr := call(t, s, "design_to_ddl", map[string]any{"design": dbml})
	if isErr || !strings.Contains(text, "id serial PRIMARY KEY") || out["database"] != "postgres" || out["format"] != "dbml" {
		t.Errorf("design_to_ddl: %v %s %v", isErr, text, out)
	}
	text, _, _ = call(t, s, "design_to_ddl", map[string]any{"design": dbml, "database": "oracle"})
	if !strings.Contains(text, "AS IDENTITY") {
		t.Errorf("oracle: %s", text)
	}
	_, out, isErr = call(t, s, "preview", map[string]any{"design": dbml, "database": "mysql"})
	if isErr || len(out["tables"].([]any)) != 2 || !strings.Contains(out["ddl"].(string), "AUTO_INCREMENT") {
		t.Errorf("preview: %v", out)
	}
	text, out, isErr = call(t, s, "generate_code", map[string]any{"language": "python", "design": dbml})
	if isErr || !strings.Contains(text, "=== customers.py ===") || !strings.Contains(text, "=== schema.sql") || len(out["files"].([]any)) == 0 {
		t.Errorf("generate_code: %v %.300s", isErr, text)
	}
	text, _, isErr = call(t, s, "generate_code", map[string]any{"language": "csharp", "database": "sqlite",
		"ddl": "CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT NOT NULL)"})
	if isErr || !strings.Contains(text, "Dapper") || strings.Contains(text, "schema.sql") {
		t.Errorf("generate_code from ddl: %.300s", text)
	}

	for _, tc := range []struct {
		tool string
		args map[string]any
		msg  string
	}{
		{"design_to_ddl", map[string]any{}, "design is empty"},
		{"design_to_ddl", map[string]any{"design": "Table a {\n id int [ref: > b.id]\n}"}, "unknown table"},
		{"preview", map[string]any{}, "give ddl or design"},
		{"preview", map[string]any{"ddl": "CREATE TABLE a (id int)", "design": dbml}, "give one of"},
		{"generate_code", map[string]any{"language": "cobol", "design": dbml}, "language must be"},
		{"generate_code", map[string]any{"language": "rust", "design": dbml, "database": "oracle"}, "no Oracle"},
		{"generate_code", map[string]any{"language": "python", "design": dbml, "dst_dir": "x"}, "does not write files"},
		{"preview", map[string]any{"database_url": "postgres://x"}, "does not connect"},
	} {
		text, _, isErr := call(t, s, tc.tool, tc.args)
		if !isErr || !strings.Contains(text, tc.msg) {
			t.Errorf("%s %v: %v %q, want an error with %q", tc.tool, tc.args, isErr, text, tc.msg)
		}
	}
}

func TestLocal(t *testing.T) {
	root := t.TempDir()
	read := func(_ context.Context, driver, url string) (*schema.Schema, error) {
		return schema.FromDDL("CREATE TABLE pets (id serial PRIMARY KEY, name text NOT NULL);"+
			"CREATE TABLE toys (id serial PRIMARY KEY, pet_id int REFERENCES pets (id))", driver, "x")
	}
	s := New(Options{Root: root, ReadSchema: read, DefaultURL: "postgres://me:secret@db/x"})
	if got := strings.Join(toolNames(t, s), ","); got != "design_to_ddl,preview,generate_code,read_schema" {
		t.Errorf("tools %s", got)
	}

	_, out, isErr := call(t, s, "design_to_ddl", map[string]any{"design": dbml, "migrations_dir": "cfg/DB"})
	if isErr || len(out["written"].([]any)) != 2 {
		t.Fatalf("migrations: %v", out)
	}
	if b, err := os.ReadFile(filepath.Join(root, "cfg/DB/table/orders.ddl")); err != nil || !bytes.HasPrefix(b, []byte("CREATE TABLE orders")) {
		t.Errorf("table/orders.ddl: %v %s", err, b)
	}
	text, _, isErr := call(t, s, "design_to_ddl", map[string]any{"design": dbml, "database": "mysql", "migrations_dir": "cfg/DB"})
	if !isErr || !strings.Contains(text, "PostgreSQL only") {
		t.Errorf("mysql migrations: %s", text)
	}

	text, out, isErr = call(t, s, "generate_code", map[string]any{"language": "kotlin", "design": dbml, "dst_dir": "src/db"})
	if isErr || !strings.Contains(text, "src/db/") || len(out["written"].([]any)) == 0 {
		t.Fatalf("dst_dir: %s", text)
	}
	for _, p := range out["written"].([]any) {
		if _, err := os.Stat(filepath.Join(root, p.(string))); err != nil {
			t.Error(err)
		}
	}
	// proto into the project: a second run keeps the edited Makefile and the field numbers
	text, out, isErr = call(t, s, "generate_code", map[string]any{"language": "proto", "transport": "connect", "design": dbml, "dst_dir": "api"})
	if isErr || !strings.Contains(text, "connect-go") || out["transport"] != "connect" {
		t.Fatalf("proto: %s", text)
	}
	if _, err := os.Stat(filepath.Join(root, "api/proto/db/v1/orders.proto")); err != nil {
		t.Error(err)
	}
	if err := os.WriteFile(filepath.Join(root, "api/Makefile"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	text, _, isErr = call(t, s, "generate_code", map[string]any{"language": "proto", "design": dbml, "dst_dir": "api"})
	if isErr || strings.Contains(text, "api/Makefile") || !strings.Contains(text, "api/server/orders.go") {
		t.Errorf("proto again: %s", text)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "api/Makefile")); string(b) != "mine" {
		t.Errorf("Makefile was overwritten: %s", b)
	}

	for _, dir := range []string{"../out", "/etc"} {
		if text, _, isErr := call(t, s, "generate_code", map[string]any{"language": "python", "design": dbml, "dst_dir": dir}); !isErr || !strings.Contains(text, "outside") {
			t.Errorf("dst_dir %s: %s", dir, text)
		}
	}

	// read_schema and generate from the default DATABASE_URL
	_, out, isErr = call(t, s, "read_schema", map[string]any{"tables": []string{"toys"}})
	if isErr || len(out["tables"].([]any)) != 1 || out["database"] != "postgres" {
		t.Errorf("read_schema: %v", out)
	}
	text, _, isErr = call(t, s, "generate_code", map[string]any{"language": "python"})
	if isErr || !strings.Contains(text, "pets.py") {
		t.Errorf("generate from the database: %.200s", text)
	}
	failing := New(Options{ReadSchema: func(context.Context, string, string) (*schema.Schema, error) {
		return nil, io.ErrUnexpectedEOF
	}})
	text, _, _ = call(t, failing, "read_schema", map[string]any{"database_url": "mysql://root:pw@h:3306/db"})
	if !strings.Contains(text, "root:***@h") || strings.Contains(text, "pw") {
		t.Errorf("the password must be hidden: %s", text)
	}
}

func TestDriverOf(t *testing.T) {
	for url, want := range map[string]string{
		"postgres://u@h/db": "postgres", "postgresql://h/db": "postgres", "mysql://u:p@h/db": "mysql",
		"u:p@tcp(h:3306)/db": "mysql", "file:app.db": "sqlite", "data/app.sqlite3": "sqlite",
		"oracle://u:p@h:1521/svc": "oracle", "http://x": "",
	} {
		if got := DriverOf(url); got != want {
			t.Errorf("DriverOf(%s) = %q, want %q", url, got, want)
		}
	}
}

func TestStdio(t *testing.T) {
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		``,
		`{"jsonrpc":"2.0","id":"two","method":"tools/list"}`,
	}, "\n")
	var out bytes.Buffer
	if err := New(Options{}).ServeStdio(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(out.String(), `"id":"two"`) || !strings.Contains(out.String(), `"id":1`) {
		t.Errorf("stdio answers:\n%s", out.String())
	}
}

func TestHTTP(t *testing.T) {
	srv := httptest.NewServer(New(Options{}))
	defer srv.Close()
	post := func(body string) *http.Response {
		resp, err := http.Post(srv.URL, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	resp := post(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/json" || !bytes.Contains(b, []byte("design_to_ddl")) {
		t.Errorf("POST: %d %s", resp.StatusCode, b)
	}
	resp = post(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Errorf("notification: %d", resp.StatusCode)
	}
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", resp.StatusCode)
	}
}
