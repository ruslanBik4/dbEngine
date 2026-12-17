// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ruslanBik4/dbEngine/generators/codegenapi"
	"github.com/ruslanBik4/dbEngine/generators/design"
	"github.com/ruslanBik4/dbEngine/generators/proto"
	"github.com/ruslanBik4/dbEngine/generators/schema"
)

type tool struct {
	name, title, description string
	properties               map[string]any
	required                 []string
	readOnly, openWorld      bool
	run                      func(ctx context.Context, args json.RawMessage) (string, any, error)
}

func (t tool) describe() map[string]any {
	input := map[string]any{"type": "object", "properties": t.properties}
	if len(t.required) > 0 {
		input["required"] = t.required
	}

	return map[string]any{
		"name": t.name, "title": t.title, "description": t.description, "inputSchema": input,
		"annotations": map[string]any{"title": t.title, "readOnlyHint": t.readOnly, "destructiveHint": false,
			"idempotentHint": true, "openWorldHint": t.openWorld},
	}
}

// args are the arguments of every tool; each tool reads the ones it declares.
type args struct {
	Design        string   `json:"design"`
	Format        string   `json:"format"`
	DDL           string   `json:"ddl"`
	Database      string   `json:"database"`
	DatabaseURL   string   `json:"database_url"`
	Language      string   `json:"language"`
	Package       string   `json:"package"`
	Transport     string   `json:"transport"`
	Module        string   `json:"module"`
	DstDir        string   `json:"dst_dir"`
	MigrationsDir string   `json:"migrations_dir"`
	Tables        []string `json:"tables"`
}

func parseArgs(raw json.RawMessage) (*args, error) {
	var a args
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errorf("arguments: %v", err)
	}
	return &a, nil
}

var (
	propDesign = map[string]any{"type": "string", "description": "the design: DBML (dbdiagram.io), Mermaid erDiagram " +
		"(a Markdown text with a mermaid block works), Prisma schema, D2 with sql_table shapes, a draw.io (diagrams.net) " +
		"file with Entity Relation shapes, a PlantUML IE diagram, or an OpenAPI / Swagger document (its schemas)"}
	propFormat = map[string]any{"type": "string", "enum": design.Formats,
		"description": "format of the design; found from the text when omitted"}
	propDDL = map[string]any{"type": "string", "description": "CREATE TABLE statements (pg_dump -s and " +
		"mysqldump --no-data output work), with optional CREATE UNIQUE INDEX, ALTER TABLE ... ADD PRIMARY KEY/UNIQUE, COMMENT ON"}
	propDatabase = map[string]any{"type": "string", "enum": []string{"postgres", "mysql", "mariadb", "sqlite", "oracle"},
		"description": "the database: the SQL dialect of the DDL and of the generated SQL. With a design it defaults " +
			"to the database the design names, else postgres"}
)

func languageNames() []string {
	names := make([]string, 0, len(codegenapi.Languages))
	for name := range codegenapi.Languages {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *Server) makeTools() []tool {
	local := s.opt.Root != ""
	withURL := s.opt.ReadSchema != nil
	urlProp := map[string]any{"type": "string", "description": "URL of a live database to read the tables from, " +
		"such as postgres://user:pass@host:5432/db, mysql://user:pass@host:3306/db, file:app.db (SQLite) or " +
		"oracle://user:pass@host:1521/service"}
	if s.opt.DefaultURL != "" {
		urlProp["description"] = urlProp["description"].(string) + "; DATABASE_URL of the environment when omitted"
	}

	// design_to_ddl
	ddlProps := map[string]any{"design": propDesign, "format": propFormat, "database": propDatabase}
	ddlDesc := "Turn a database design written in DBML, Mermaid erDiagram, Prisma schema or D2 into CREATE TABLE " +
		"statements for PostgreSQL, MySQL/MariaDB, SQLite or Oracle, with that database's types: serial / " +
		"AUTO_INCREMENT / rowid / identity keys, enums, arrays, defaults, comments, indexes and foreign keys in dependency order."
	if local {
		ddlProps["migrations_dir"] = map[string]any{"type": "string", "description": "PostgreSQL only: also write the " +
			"files of dbEngine migrations into this folder of the project (types/*.ddl, table/*.ddl), such as cfg/DB"}
		ddlDesc += " Can also write PostgreSQL migration files for dbEngine (migrations_dir)."
	}
	tools := []tool{{
		name: "design_to_ddl", title: "Design to DDL", description: ddlDesc,
		properties: ddlProps, required: []string{"design"}, readOnly: !local, run: s.designToDDL,
	}}

	// preview
	previewProps := map[string]any{"ddl": propDDL, "design": propDesign, "format": propFormat, "database": propDatabase}
	previewDesc := "Describe the tables as dbEngine's code generators read them: columns with database and logical " +
		"types, nullability, primary key, auto-increment, the unique key used for upsert. Give ddl or design"
	if withURL {
		previewProps["database_url"] = urlProp
		previewDesc += " (or database_url)"
	}
	tools = append(tools, tool{
		name: "preview", title: "Preview tables", description: previewDesc + ".",
		properties: previewProps, readOnly: true, openWorld: withURL, run: s.preview,
	})

	// generate_code
	if !s.opt.NoGenerate {
		genProps := map[string]any{
			"language": map[string]any{"type": "string", "enum": languageNames(),
				"description": "csharp = Dapper, rust = sqlx (no Oracle), kotlin = Exposed, cpp = SOCI, python = dataclasses + DB-API, " +
					"proto = .proto files with a CRUD service per table, buf setup and a Go server (a Go module)"},
			"package": map[string]any{"type": "string", "description": "C# namespace, Kotlin package, C++ namespace or " +
				"protobuf package (proto, db.v1 by default); ignored for Rust and Python"},
			"transport": map[string]any{"type": "string", "enum": []string{"grpc", "connect"},
				"description": "proto only: grpc = grpc-go server (default), connect = connect-go server (gRPC, gRPC-Web and HTTP/JSON)"},
			"module": map[string]any{"type": "string", "description": "proto only: Go module path, example.com/db by default"},
			"ddl":    propDDL, "design": propDesign, "format": propFormat, "database": propDatabase,
		}
		genDesc := "Generate models and data-access code for every table: C# (Dapper), Rust (sqlx), Kotlin (Exposed), " +
			"C++ (SOCI), Python (dataclasses + DB-API), or a Protocol Buffers API with a Go gRPC/Connect server (proto), with SQL written for the database (RETURNING, ON CONFLICT, " +
			"ON DUPLICATE KEY, MERGE, identity columns ...). Give ddl or design"
		if withURL {
			genProps["database_url"] = urlProp
			genDesc += " or database_url"
		}
		genDesc += "."
		if local {
			genProps["dst_dir"] = map[string]any{"type": "string", "description": "folder of the project to write the " +
				"files to; when omitted the files are returned in the answer"}
			genDesc += " With dst_dir the files are written into the project and only their paths are returned."
		}
		tools = append(tools, tool{
			name: "generate_code", title: "Generate data-access code", description: genDesc,
			properties: genProps, required: []string{"language"}, readOnly: !local, openWorld: withURL, run: s.generate,
		})
	}

	// read_schema
	if withURL {
		tools = append(tools, tool{
			name: "read_schema", title: "Read a live database",
			description: "Read the tables of a live PostgreSQL, MySQL/MariaDB, SQLite or Oracle database: columns, " +
				"types, keys, auto-increment and unique keys, as dbEngine's generators see them.",
			properties: map[string]any{
				"database_url": urlProp,
				"database":     map[string]any{"type": "string", "enum": []string{"postgres", "mysql", "sqlite", "oracle"}, "description": "found from the URL when omitted"},
				"tables":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "only these tables"},
			},
			readOnly: true, openWorld: true, run: s.readSchema,
		})
	}

	return tools
}

func (s *Server) designToDDL(_ context.Context, raw json.RawMessage) (string, any, error) {
	a, err := parseArgs(raw)
	if err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(a.Design) == "" {
		return "", nil, errorf("design is empty: send a DBML, Mermaid erDiagram, Prisma or D2 design")
	}
	req := codegenapi.Request{Design: a.Design, Format: a.Format, Database: a.Database}
	sch, err := s.opt.Limits.Parse(&req, false)
	if err != nil {
		return "", nil, err
	}
	out := map[string]any{"database": req.Database, "format": req.Format, "tables": tableNames(sch), "ddl": req.DDL}
	text := req.DDL

	if a.MigrationsDir != "" {
		if s.opt.Root == "" {
			return "", nil, errorf("this server does not write files: leave out migrations_dir")
		}
		if codegenapi.Databases[req.Database] != schema.Postgres {
			return "", nil, errorf("dbEngine migrations are PostgreSQL only; %s DDL is in the answer", req.Database)
		}
		m, err := design.Parse(req.Format, a.Design)
		if err != nil {
			return "", nil, err
		}
		files, err := m.MigrationFiles()
		if err != nil {
			return "", nil, err
		}
		written, err := s.write(a.MigrationsDir, files)
		if err != nil {
			return "", nil, err
		}
		out["written"] = written
		text += fmt.Sprintf("\n-- wrote %d migration files to %s: start dbEngine with CfgDB.PathCfg = %q\n",
			len(written), a.MigrationsDir, a.MigrationsDir)
	}

	return text, out, nil
}

// source reads the tables from ddl, design or database_url.
func (s *Server) source(ctx context.Context, a *args, needLanguage bool) (*schema.Schema, *codegenapi.Request, error) {
	req := &codegenapi.Request{DDL: a.DDL, Design: a.Design, Format: a.Format, Database: a.Database,
		Language: a.Language, Package: a.Package, Transport: a.Transport, Module: a.Module}
	given := 0
	for _, v := range []string{a.DDL, a.Design, a.DatabaseURL} {
		if strings.TrimSpace(v) != "" {
			given++
		}
	}
	if given == 0 && s.opt.ReadSchema != nil && s.opt.DefaultURL != "" {
		a.DatabaseURL = s.opt.DefaultURL
		given = 1
	}
	switch {
	case given > 1:
		return nil, nil, errorf("give one of ddl, design or database_url")
	case given == 0 && s.opt.ReadSchema != nil:
		return nil, nil, errorf("give ddl, design or database_url")
	case given == 0:
		return nil, nil, errorf("give ddl or design")
	}
	if a.DatabaseURL == "" {
		sch, err := s.opt.Limits.Parse(req, needLanguage)
		return sch, req, err
	}

	if s.opt.ReadSchema == nil {
		return nil, nil, errorf("this server does not connect to databases: send ddl or design")
	}
	sch, driver, err := s.read(ctx, a.DatabaseURL, a.Database)
	if err != nil {
		return nil, nil, err
	}
	req.Database = driver
	if needLanguage {
		if err := codegenapi.NormalizeLanguage(req); err != nil {
			return nil, nil, err
		}
	}

	return sch, req, nil
}

func (s *Server) read(ctx context.Context, url, database string) (*schema.Schema, string, error) {
	driver := codegenapi.Databases[strings.ToLower(database)]
	if driver == "" {
		if driver = DriverOf(url); driver == "" {
			return nil, "", errorf("cannot tell the database of %s: set database", redact(url))
		}
	}
	sch, err := s.opt.ReadSchema(ctx, driver, url)
	if err != nil {
		return nil, "", errorf("read %s: %v", redact(url), err)
	}

	return sch, driver, nil
}

func (s *Server) preview(ctx context.Context, raw json.RawMessage) (string, any, error) {
	a, err := parseArgs(raw)
	if err != nil {
		return "", nil, err
	}
	sch, req, err := s.source(ctx, a, false)
	if err != nil {
		return "", nil, err
	}
	res := codegenapi.PreviewOf(sch, req)

	return indent(res), res, nil
}

func (s *Server) readSchema(ctx context.Context, raw json.RawMessage) (string, any, error) {
	a, err := parseArgs(raw)
	if err != nil {
		return "", nil, err
	}
	url := a.DatabaseURL
	if url == "" {
		if url = s.opt.DefaultURL; url == "" {
			return "", nil, errorf("database_url is empty and DATABASE_URL is not set")
		}
	}
	sch, driver, err := s.read(ctx, url, a.Database)
	if err != nil {
		return "", nil, err
	}
	if len(a.Tables) > 0 {
		keep := map[string]bool{}
		for _, t := range a.Tables {
			keep[strings.ToLower(t)] = true
		}
		var tables []schema.Table
		for _, t := range sch.Tables {
			if keep[strings.ToLower(t.Name)] {
				tables = append(tables, t)
			}
		}
		sch.Tables = tables
	}
	res := codegenapi.Preview(sch, driver)

	return indent(res), res, nil
}

func (s *Server) generate(ctx context.Context, raw json.RawMessage) (string, any, error) {
	a, err := parseArgs(raw)
	if err != nil {
		return "", nil, err
	}
	sch, req, err := s.source(ctx, a, true)
	if err != nil {
		return "", nil, err
	}
	res, err := codegenapi.Generate(sch, req)
	if err != nil {
		return "", nil, err
	}

	var b strings.Builder
	if a.DstDir != "" && res.Language == "proto" && s.opt.Root != "" {
		// into the project: keep field numbers and edited files, as the command line does
		written, err := s.writeProto(sch, req, a.DstDir, res)
		if err != nil {
			return "", nil, err
		}
		_, _ = fmt.Fprintf(&b, "%s (%s) for %d tables of %s, written:\n", res.Language, res.Library, len(res.Tables), res.Database)
		for _, p := range written {
			b.WriteString("  " + p + "\n")
		}
		b.WriteString("\nNext: make tools && make generate, then DATABASE_URL=... make run\n")
		out := map[string]any{"language": res.Language, "library": res.Library, "database": res.Database,
			"transport": res.Transport, "module": res.Module, "tables": res.Tables, "written": written}
		return b.String(), out, nil
	}
	if a.DstDir != "" {
		if s.opt.Root == "" {
			return "", nil, errorf("this server does not write files: leave out dst_dir")
		}
		files := make(map[string]string, len(res.Files))
		for _, f := range res.Files {
			files[f.Path] = f.Content
		}
		written, err := s.write(a.DstDir, files)
		if err != nil {
			return "", nil, err
		}
		_, _ = fmt.Fprintf(&b, "%s (%s) code for %d tables of %s, written:\n", res.Language, res.Library, len(res.Tables), res.Database)
		for _, p := range written {
			b.WriteString("  " + p + "\n")
		}
		out := map[string]any{"language": res.Language, "library": res.Library, "database": res.Database,
			"tables": res.Tables, "written": written}
		if res.DDL != "" {
			out["ddl"] = res.DDL
			b.WriteString("\nDDL made from the design:\n" + res.DDL)
		}
		return b.String(), out, nil
	}

	_, _ = fmt.Fprintf(&b, "%s (%s) code for %d tables of %s:\n", res.Language, res.Library, len(res.Tables), res.Database)
	if res.DDL != "" {
		b.WriteString("\n=== schema.sql (made from the design) ===\n" + res.DDL)
	}
	for _, f := range res.Files {
		_, _ = fmt.Fprintf(&b, "\n=== %s ===\n%s", f.Path, f.Content)
		if !strings.HasSuffix(f.Content, "\n") {
			b.WriteString("\n")
		}
	}

	return b.String(), res, nil
}

// write writes files into dir under the root and returns their paths relative to the root.
// writeProto runs the proto generator in dir: the existing .proto files keep
// their field numbers and edited scaffolding (go.mod, Makefile, cmd/server ...)
// is kept. It returns the files it wrote.
func (s *Server) writeProto(sch *schema.Schema, req *codegenapi.Request, dir string, res *codegenapi.Response) ([]string, error) {
	base, err := s.inRoot(dir)
	if err != nil {
		return nil, err
	}
	existed := map[string]bool{}
	for _, f := range res.Files {
		if _, err := os.Stat(filepath.Join(base, filepath.FromSlash(f.Path))); err == nil {
			existed[f.Path] = true
		}
	}
	err = proto.Generate(sch, proto.Options{Dst: base, Package: req.Package, Module: req.Module, Transport: req.Transport})
	if err != nil {
		return nil, err
	}

	var written []string
	for _, f := range res.Files {
		generated := strings.HasPrefix(f.Path, "proto/") || strings.HasPrefix(f.Path, "server/")
		if generated || !existed[f.Path] {
			rel, _ := filepath.Rel(s.opt.Root, filepath.Join(base, filepath.FromSlash(f.Path)))
			written = append(written, filepath.ToSlash(rel))
		}
	}

	return written, nil
}

func (s *Server) write(dir string, files map[string]string) ([]string, error) {
	base, err := s.inRoot(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	written := make([]string, 0, len(names))
	for _, name := range names {
		path := filepath.Join(base, filepath.FromSlash(name))
		if rel, err := filepath.Rel(base, path); err != nil || strings.HasPrefix(rel, "..") {
			return written, errorf("file %s is outside %s", name, dir)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return written, err
		}
		if err := os.WriteFile(path, []byte(files[name]), 0o644); err != nil {
			return written, err
		}
		rel, _ := filepath.Rel(s.opt.Root, path)
		written = append(written, filepath.ToSlash(rel))
	}

	return written, nil
}

// inRoot resolves dir inside the root folder, refusing paths that leave it.
func (s *Server) inRoot(dir string) (string, error) {
	root, err := filepath.Abs(s.opt.Root)
	if err != nil {
		return "", err
	}
	path := dir
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path = filepath.Clean(path)
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errorf("%s is outside the project folder %s", dir, root)
	}

	return path, nil
}

// DriverOf tells the database of a URL: postgres, mysql, sqlite, oracle, or "".
func DriverOf(url string) string {
	low := strings.ToLower(url)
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

// redact hides the password of a URL in messages.
func redact(url string) string {
	at := strings.LastIndex(url, "@")
	scheme := strings.Index(url, "://")
	if at < 0 || scheme < 0 || at < scheme {
		return url
	}
	userinfo := url[scheme+3 : at]
	if user, _, ok := strings.Cut(userinfo, ":"); ok {
		return url[:scheme+3] + user + ":***" + url[at:]
	}
	return url
}

func tableNames(s *schema.Schema) []string {
	names := make([]string, 0, len(s.Tables))
	for _, t := range s.Tables {
		names = append(names, t.Name)
	}
	return names
}

func indent(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}
