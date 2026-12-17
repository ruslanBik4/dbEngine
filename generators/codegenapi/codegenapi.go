// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package codegenapi is the core of the code generation API: it validates a
// request (SQL dialect, target language, CREATE TABLE statements or a database
// design in DBML, Mermaid erDiagram, Prisma or D2), reads the tables with
// schema.FromDDL and runs the C#, Rust, Kotlin, C++ or Python generator,
// returning the files in memory. A design is first turned into the DDL of the
// database with generators/design. It also describes the API (JSON
// Schemas, examples, OpenAPI document) for marketplaces and agents.
//
// It knows nothing about HTTP frameworks or payments: x402pay/cmd/x402-server
// serves it with net/http, gozaurus serves it from its httpgo (fasthttp) gate.
package codegenapi

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ruslanBik4/dbEngine/generators/cpp"
	"github.com/ruslanBik4/dbEngine/generators/csharp"
	"github.com/ruslanBik4/dbEngine/generators/design"
	"github.com/ruslanBik4/dbEngine/generators/kotlin"
	"github.com/ruslanBik4/dbEngine/generators/proto"
	"github.com/ruslanBik4/dbEngine/generators/python"
	"github.com/ruslanBik4/dbEngine/generators/rust"
	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// Databases maps the accepted database names to schema families.
var Databases = map[string]string{
	"postgres": schema.Postgres, "postgresql": schema.Postgres, "mysql": schema.MySQL, "mariadb": schema.MySQL,
	"sqlite": schema.SQLite, "oracle": schema.Oracle,
}

// Languages maps the target languages to the library the generated code uses.
var Languages = map[string]string{
	"csharp": "Dapper",
	"rust":   "sqlx",
	"kotlin": "Exposed",
	"cpp":    "SOCI",
	"python": "DB-API (dataclasses)",
	"proto":  "Protocol Buffers + Go server (grpc-go or connect-go)",
}

// ProtoLibraries name the library of a proto answer by its transport.
var ProtoLibraries = map[string]string{
	proto.GRPC:    "Protocol Buffers + grpc-go server",
	proto.Connect: "Protocol Buffers + connect-go server",
}

var languageAliases = map[string]string{"c#": "csharp", "cs": "csharp", "rs": "rust", "kt": "kotlin", "c++": "cpp", "py": "python",
	"protobuf": "proto", "grpc": "proto", "connect": "proto"}

var defaultPackages = map[string]string{"csharp": "Generated.Data", "kotlin": "generated.db", "cpp": "db"}

var regPackage = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}(\.[A-Za-z_][A-Za-z0-9_]{0,63}){0,7}$`)

// Request is the body of the generate and preview endpoints. It carries either
// DDL or a Design; with a design Database may be empty: then it is the database
// the design names (DBML Project database_type, Prisma datasource), else postgres.
type Request struct {
	Database string `json:"database"`
	Language string `json:"language,omitempty"`
	DDL      string `json:"ddl,omitempty"`
	Design   string `json:"design,omitempty"`
	Format   string `json:"format,omitempty"` // of the design: dbml, mermaid, prisma, d2, drawio, plantuml, openapi; found from the text when empty
	Package  string `json:"package,omitempty"`
	// Transport of a proto server: grpc (default) or connect.
	Transport string `json:"transport,omitempty"`
	// Module is the Go module path of a proto answer, example.com/<database> by default.
	Module string `json:"module,omitempty"`
}

// Formats of designs.
var Formats = design.Formats

// File is one generated file.
type File struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Response is the answer of the generate endpoint.
type Response struct {
	Language string `json:"language"`
	Library  string `json:"library"`
	Database string `json:"database"`
	Package  string `json:"package,omitempty"`
	// Transport and Module of a proto answer.
	Transport string   `json:"transport,omitempty"`
	Module    string   `json:"module,omitempty"`
	Tables    []string `json:"tables"`
	Files     []File   `json:"files"`
	DDL       string   `json:"ddl,omitempty"` // the CREATE TABLE statements made from the design
}

// BadRequestError is an input error: answer it with 400, so a paid request is not charged.
type BadRequestError struct{ Msg string }

func (e *BadRequestError) Error() string { return e.Msg }

func badRequest(format string, args ...any) error {
	return &BadRequestError{fmt.Sprintf(format, args...)}
}

// IsBadRequest reports whether err is an input error.
func IsBadRequest(err error) bool {
	var bad *BadRequestError
	return errors.As(err, &bad)
}

// Limits of one request.
type Limits struct {
	MaxDDLBytes int
	MaxTables   int
}

// DefaultLimits are used when a Limits field is zero.
var DefaultLimits = Limits{MaxDDLBytes: 256 << 10, MaxTables: 300}

// Parse validates req, normalizes its fields (database and language names,
// default package) and reads the tables of its DDL. needLanguage is false for
// the preview, which takes no language.
func (l Limits) Parse(req *Request, needLanguage bool) (*schema.Schema, error) {
	if l.MaxDDLBytes <= 0 {
		l.MaxDDLBytes = DefaultLimits.MaxDDLBytes
	}
	if l.MaxTables <= 0 {
		l.MaxTables = DefaultLimits.MaxTables
	}

	var model *design.Model
	if strings.TrimSpace(req.Design) != "" {
		if strings.TrimSpace(req.DDL) != "" {
			return nil, badRequest("send either ddl or design, not both")
		}
		var err error
		if model, err = l.parseDesign(req); err != nil {
			return nil, err
		}
	}

	db := strings.ToLower(strings.TrimSpace(req.Database))
	driver, ok := Databases[db]
	if !ok {
		return nil, badRequest("database must be one of postgres, mysql, mariadb, sqlite, oracle")
	}
	req.Database = db

	if needLanguage {
		if err := normalizeLanguage(req, driver); err != nil {
			return nil, err
		}
	}

	if model != nil {
		ddl, err := model.DDL(driver)
		if err != nil {
			return nil, badRequest("design: %v", err)
		}
		req.DDL = ddl
	} else {
		if strings.TrimSpace(req.DDL) == "" {
			return nil, badRequest("ddl is empty: send CREATE TABLE statements, or a design in dbml, mermaid, prisma, d2, drawio, plantuml or openapi")
		}
		if len(req.DDL) > l.MaxDDLBytes {
			return nil, badRequest("ddl is longer than %d bytes", l.MaxDDLBytes)
		}
	}

	s, err := schema.FromDDL(req.DDL, driver, "db")
	if err != nil {
		return nil, badRequest("ddl: %v", err)
	}
	if len(s.Tables) > l.MaxTables {
		return nil, badRequest("ddl declares %d tables, the limit is %d", len(s.Tables), l.MaxTables)
	}

	return s, nil
}

// parseDesign reads req.Design, normalizes req.Format and fills an empty
// req.Database with the database the design names, else postgres.
func (l Limits) parseDesign(req *Request) (*design.Model, error) {
	if len(req.Design) > l.MaxDDLBytes {
		return nil, badRequest("design is longer than %d bytes", l.MaxDDLBytes)
	}
	format := strings.TrimSpace(req.Format)
	switch {
	case format == "":
		if format = design.Detect("", req.Design); format == "" {
			return nil, badRequest("cannot tell the format of the design: set format to one of %s",
				strings.Join(Formats, ", "))
		}
	case design.NormalizeFormat(format) != "":
		format = design.NormalizeFormat(format)
	default:
		return nil, badRequest("format must be one of %s", strings.Join(Formats, ", "))
	}
	req.Format = format

	m, err := design.Parse(format, req.Design)
	if err != nil {
		return nil, badRequest("design (%s): %v", format, err)
	}
	if len(m.Tables) > l.MaxTables {
		return nil, badRequest("design declares %d tables, the limit is %d", len(m.Tables), l.MaxTables)
	}
	if strings.TrimSpace(req.Database) == "" {
		req.Database = design.Driver(m.Database)
		if req.Database == "" {
			req.Database = schema.Postgres
		}
	}

	return m, nil
}

// NormalizeLanguage checks and normalizes the language and package of a request
// for its database, as Parse does; for a schema that does not come from DDL.
func NormalizeLanguage(req *Request) error {
	db := strings.ToLower(strings.TrimSpace(req.Database))
	driver, ok := Databases[db]
	if !ok {
		return badRequest("database must be one of postgres, mysql, mariadb, sqlite, oracle")
	}
	req.Database = db

	return normalizeLanguage(req, driver)
}

func normalizeLanguage(req *Request, driver string) error {
	lang := strings.ToLower(strings.TrimSpace(req.Language))
	if lang == "connect" && strings.TrimSpace(req.Transport) == "" {
		req.Transport = proto.Connect
	}
	if alias, ok := languageAliases[lang]; ok {
		lang = alias
	}
	if _, ok := Languages[lang]; !ok {
		return badRequest("language must be one of csharp, rust, kotlin, cpp, python, proto")
	}
	if lang == "rust" && driver == schema.Oracle {
		return badRequest("rust (sqlx) has no Oracle driver: use csharp, kotlin, cpp, python or proto for oracle")
	}
	req.Language = lang

	if lang == "proto" {
		opt := proto.Options{Package: req.Package, Module: req.Module, Transport: req.Transport}
		if err := opt.Normalize("db"); err != nil {
			return badRequest("%s", strings.TrimPrefix(err.Error(), "proto: "))
		}
		req.Package, req.Module, req.Transport = opt.Package, opt.Module, opt.Transport
		return nil
	}
	req.Transport, req.Module = "", ""

	if lang == "rust" || lang == "python" {
		req.Package = ""
		return nil
	}
	if req.Package = strings.TrimSpace(req.Package); req.Package == "" {
		req.Package = defaultPackages[lang]
	}
	if !regPackage.MatchString(req.Package) {
		return badRequest("package must be dot separated identifiers, such as Shop.Data")
	}

	return nil
}

// Generate writes the code for s into a temporary folder and returns its files;
// req must have passed Parse with needLanguage.
func Generate(s *schema.Schema, req *Request) (*Response, error) {
	dir, err := os.MkdirTemp("", "codegen-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	switch req.Language {
	case "csharp":
		err = csharp.Generate(s, csharp.Options{Dst: dir, Namespace: req.Package})
	case "rust":
		err = rust.Generate(s, rust.Options{Dst: dir})
	case "kotlin":
		err = kotlin.Generate(s, kotlin.Options{Dst: dir, Package: req.Package})
	case "cpp":
		err = cpp.Generate(s, cpp.Options{Dst: dir, Namespace: schema.Snake(req.Package)})
	case "python":
		err = python.Generate(s, python.Options{Dst: dir})
	case "proto":
		err = proto.Generate(s, proto.Options{Dst: dir, Package: req.Package, Module: req.Module, Transport: req.Transport})
	default:
		err = badRequest("unknown language %q", req.Language)
	}
	if err != nil {
		if errors.Is(err, rust.ErrOracle) {
			return nil, badRequest("%v", err)
		}
		return nil, err
	}

	res := &Response{Language: req.Language, Library: Languages[req.Language], Database: req.Database,
		Package: req.Package, Transport: req.Transport, Module: req.Module, Tables: make([]string, 0, len(s.Tables)), Files: []File{}}
	if lib, ok := ProtoLibraries[req.Transport]; ok && req.Language == "proto" {
		res.Library = lib
	}
	if req.Design != "" {
		res.DDL = req.DDL
	}
	for _, t := range s.Tables {
		res.Tables = append(res.Tables, t.Name)
	}

	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		res.Files = append(res.Files, File{Path: filepath.ToSlash(rel), Content: string(b)})

		return nil
	})
	sort.Slice(res.Files, func(i, j int) bool { return res.Files[i].Path < res.Files[j].Path })

	return res, err
}

// PreviewColumn describes a column as the generators see it.
type PreviewColumn struct {
	Name          string `json:"name"`
	DBType        string `json:"dbType"`
	Type          string `json:"type"`
	Array         bool   `json:"array,omitempty"`
	Nullable      bool   `json:"nullable"`
	Primary       bool   `json:"primary,omitempty"`
	AutoIncrement bool   `json:"autoIncrement,omitempty"`
	CastAs        string `json:"castAs,omitempty"`
}

// PreviewTable describes a table as the generators see it.
type PreviewTable struct {
	Name      string          `json:"name"`
	Comment   string          `json:"comment,omitempty"`
	Columns   []PreviewColumn `json:"columns"`
	Primary   []string        `json:"primaryKey"`
	UpsertOn  []string        `json:"upsertOn"`
	CanUpdate bool            `json:"canUpdate"`
	CanUpsert bool            `json:"canUpsert"`
}

// PreviewResponse is the answer of the preview endpoint.
type PreviewResponse struct {
	Database string         `json:"database"`
	Format   string         `json:"format,omitempty"` // of the design
	DDL      string         `json:"ddl,omitempty"`    // the CREATE TABLE statements made from the design
	Tables   []PreviewTable `json:"tables"`
}

// PreviewOf describes the tables of a request that has passed Parse; for a
// design it also returns the DDL made from it.
func PreviewOf(s *schema.Schema, req *Request) *PreviewResponse {
	res := Preview(s, req.Database)
	if req.Design != "" {
		res.Format, res.DDL = req.Format, req.DDL
	}

	return res
}

// Preview describes the tables read from the DDL.
func Preview(s *schema.Schema, database string) *PreviewResponse {
	res := &PreviewResponse{Database: database, Tables: []PreviewTable{}}
	for _, t := range s.Tables {
		pt := PreviewTable{Name: t.Name, Comment: t.Comment, Primary: names(t.Primary), UpsertOn: names(t.Conflict),
			CanUpdate: t.CanUpdate(), CanUpsert: t.CanUpsert()}
		for _, c := range t.Columns {
			pt.Columns = append(pt.Columns, PreviewColumn{Name: c.Name, DBType: c.DBType, Type: c.Type.String(),
				Array: c.Array, Nullable: c.Nullable, Primary: c.Primary, AutoIncrement: c.AutoIncrement, CastAs: c.Cast})
		}
		res.Tables = append(res.Tables, pt)
	}

	return res
}

func names(cols []schema.Column) []string {
	res := make([]string, 0, len(cols))
	for _, c := range cols {
		res = append(res, c.Name)
	}

	return res
}
