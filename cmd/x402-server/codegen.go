// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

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
	"github.com/ruslanBik4/dbEngine/generators/kotlin"
	"github.com/ruslanBik4/dbEngine/generators/rust"
	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// databases maps the accepted database names to schema families.
var databases = map[string]string{
	"postgres": schema.Postgres, "postgresql": schema.Postgres, "mysql": schema.MySQL, "mariadb": schema.MySQL,
	"sqlite": schema.SQLite, "oracle": schema.Oracle,
}

// languages and the library the generated code uses.
var languages = map[string]string{
	"csharp": "Dapper",
	"rust":   "sqlx",
	"kotlin": "Exposed",
	"cpp":    "SOCI",
}

var languageAliases = map[string]string{"c#": "csharp", "cs": "csharp", "rs": "rust", "kt": "kotlin", "c++": "cpp"}

var defaultPackages = map[string]string{"csharp": "Generated.Data", "kotlin": "generated.db", "cpp": "db"}

var regPackage = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}(\.[A-Za-z_][A-Za-z0-9_]{0,63}){0,7}$`)

// generateRequest is the body of /v1/generate and /v1/preview.
type generateRequest struct {
	Database string `json:"database"`
	Language string `json:"language,omitempty"`
	DDL      string `json:"ddl"`
	Package  string `json:"package,omitempty"`
}

type generatedFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type generateResponse struct {
	Language string          `json:"language"`
	Library  string          `json:"library"`
	Database string          `json:"database"`
	Package  string          `json:"package,omitempty"`
	Tables   []string        `json:"tables"`
	Files    []generatedFile `json:"files"`
}

// errBadRequest marks input errors (answered with 400, so nothing is charged).
type errBadRequest struct{ msg string }

func (e errBadRequest) Error() string { return e.msg }

func badRequest(format string, args ...any) error { return errBadRequest{fmt.Sprintf(format, args...)} }

// parse validates the request and reads the tables of its DDL.
func (cfg *config) parse(req *generateRequest, needLanguage bool) (*schema.Schema, error) {
	db := strings.ToLower(strings.TrimSpace(req.Database))
	driver, ok := databases[db]
	if !ok {
		return nil, badRequest("database must be one of postgres, mysql, mariadb, sqlite, oracle")
	}
	req.Database = db

	if needLanguage {
		lang := strings.ToLower(strings.TrimSpace(req.Language))
		if alias, ok := languageAliases[lang]; ok {
			lang = alias
		}
		if _, ok := languages[lang]; !ok {
			return nil, badRequest("language must be one of csharp, rust, kotlin, cpp")
		}
		if lang == "rust" && driver == schema.Oracle {
			return nil, badRequest("rust (sqlx) has no Oracle driver: use csharp, kotlin or cpp for oracle")
		}
		req.Language = lang

		if req.Package = strings.TrimSpace(req.Package); req.Package == "" {
			req.Package = defaultPackages[lang]
		}
		if lang != "rust" && !regPackage.MatchString(req.Package) {
			return nil, badRequest("package must be dot separated identifiers, such as Shop.Data")
		}
		if lang == "rust" {
			req.Package = ""
		}
	}

	if strings.TrimSpace(req.DDL) == "" {
		return nil, badRequest("ddl is empty: send CREATE TABLE statements")
	}
	if len(req.DDL) > cfg.MaxDDLBytes {
		return nil, badRequest("ddl is longer than %d bytes", cfg.MaxDDLBytes)
	}

	s, err := schema.FromDDL(req.DDL, driver, "db")
	if err != nil {
		return nil, badRequest("ddl: %v", err)
	}
	if len(s.Tables) > cfg.MaxTables {
		return nil, badRequest("ddl declares %d tables, the limit is %d", len(s.Tables), cfg.MaxTables)
	}

	return s, nil
}

// generate writes the code into a temporary folder and returns its files.
func generate(s *schema.Schema, req *generateRequest) (*generateResponse, error) {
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
	default:
		err = fmt.Errorf("unknown language %q", req.Language)
	}
	if err != nil {
		if errors.Is(err, rust.ErrOracle) {
			return nil, badRequest("%v", err)
		}
		return nil, err
	}

	res := &generateResponse{Language: req.Language, Library: languages[req.Language], Database: req.Database,
		Package: req.Package, Files: []generatedFile{}}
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
		res.Files = append(res.Files, generatedFile{Path: filepath.ToSlash(rel), Content: string(b)})

		return nil
	})
	sort.Slice(res.Files, func(i, j int) bool { return res.Files[i].Path < res.Files[j].Path })

	return res, err
}

// previewColumn and previewTable describe what the generator will see.
type previewColumn struct {
	Name          string `json:"name"`
	DBType        string `json:"dbType"`
	Type          string `json:"type"`
	Array         bool   `json:"array,omitempty"`
	Nullable      bool   `json:"nullable"`
	Primary       bool   `json:"primary,omitempty"`
	AutoIncrement bool   `json:"autoIncrement,omitempty"`
	CastAs        string `json:"castAs,omitempty"`
}

type previewTable struct {
	Name      string          `json:"name"`
	Comment   string          `json:"comment,omitempty"`
	Columns   []previewColumn `json:"columns"`
	Primary   []string        `json:"primaryKey"`
	UpsertOn  []string        `json:"upsertOn"`
	CanUpdate bool            `json:"canUpdate"`
	CanUpsert bool            `json:"canUpsert"`
}

type previewResponse struct {
	Database string         `json:"database"`
	Tables   []previewTable `json:"tables"`
}

func preview(s *schema.Schema, database string) *previewResponse {
	res := &previewResponse{Database: database, Tables: []previewTable{}}
	for _, t := range s.Tables {
		pt := previewTable{Name: t.Name, Comment: t.Comment, Primary: names(t.Primary), UpsertOn: names(t.Conflict),
			CanUpdate: t.CanUpdate(), CanUpsert: t.CanUpsert()}
		for _, c := range t.Columns {
			pt.Columns = append(pt.Columns, previewColumn{Name: c.Name, DBType: c.DBType, Type: c.Type.String(),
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
