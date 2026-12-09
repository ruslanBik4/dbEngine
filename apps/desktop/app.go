// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/ruslanBik4/dbEngine/generators/codegenapi"
	"github.com/ruslanBik4/dbEngine/generators/design"
	"github.com/ruslanBik4/dbEngine/generators/schema"
	"github.com/ruslanBik4/dbEngine/livedb"
)

// version is set by release builds: -ldflags "-X main.version=1.2.29".
var version = "dev"

// limits of a desktop: bigger than those of the public API
var limits = codegenapi.Limits{MaxDDLBytes: 16 << 20, MaxTables: 5000}

// App is bound to the frontend: its exported methods are window.go.main.App.*.
type App struct {
	ctx context.Context
}

// NewApp makes the application.
func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

// Input is what the window sends: one source of tables and the target.
type Input struct {
	Source   string `json:"source"` // design, ddl or url
	Text     string `json:"text"`   // the design or the DDL
	Format   string `json:"format"` // of the design; empty: found from the text
	Database string `json:"database"`
	URL      string `json:"url"`
	Language string `json:"language"`
	Package  string `json:"package"`
}

// Version of the application.
func (a *App) Version() string { return version }

// Demo returns DBENGINE_CODEGEN_DEMO: settings the window applies at start, for
// store screenshots and tests (lang=en&source=url&url=...&database=mysql&language=kotlin&run=generate&tab=code).
func (a *App) Demo() string { return os.Getenv("DBENGINE_CODEGEN_DEMO") }

// Languages are the target languages and their libraries.
func (a *App) Languages() map[string]string { return codegenapi.Languages }

// load reads the tables of the input.
func (a *App) load(in Input, needLanguage bool) (*schema.Schema, *codegenapi.Request, error) {
	req := &codegenapi.Request{Database: in.Database, Language: in.Language, Package: in.Package}
	switch in.Source {
	case "design":
		req.Design, req.Format = in.Text, in.Format
	case "ddl":
		req.DDL = in.Text
	case "url":
		if strings.TrimSpace(in.URL) == "" {
			return nil, nil, errors.New("enter the URL of the database")
		}
		ctx, cancel := context.WithTimeout(a.context(), 60*time.Second)
		defer cancel()
		driver := livedb.DriverOf(in.URL) // the URL decides; the list only when it cannot
		if driver == "" {
			driver = codegenapi.Databases[strings.ToLower(in.Database)]
		}
		s, err := livedb.ReadSchema(ctx, driver, strings.TrimSpace(in.URL))
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", livedb.Redact(in.URL), err)
		}
		req.Database = driver
		if in.Database == "mariadb" && driver == schema.MySQL {
			req.Database = "mariadb"
		}
		if needLanguage {
			if err := codegenapi.NormalizeLanguage(req); err != nil {
				return nil, nil, err
			}
		}
		return s, req, nil
	default:
		return nil, nil, fmt.Errorf("unknown source %q", in.Source)
	}
	s, err := limits.Parse(req, needLanguage)
	return s, req, err
}

func (a *App) context() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

// Preview describes the tables; for a design it also returns the DDL made from it.
func (a *App) Preview(in Input) (*codegenapi.PreviewResponse, error) {
	s, req, err := a.load(in, false)
	if err != nil {
		return nil, err
	}
	return codegenapi.PreviewOf(s, req), nil
}

// Result is the code with the tables it was made from.
type Result struct {
	Code    *codegenapi.Response        `json:"code"`
	Preview *codegenapi.PreviewResponse `json:"preview"`
}

// Generate writes the code in memory and describes the tables, reading them once.
func (a *App) Generate(in Input) (*Result, error) {
	s, req, err := a.load(in, true)
	if err != nil {
		return nil, err
	}
	code, err := codegenapi.Generate(s, req)
	if err != nil {
		return nil, err
	}
	return &Result{Code: code, Preview: codegenapi.PreviewOf(s, req)}, nil
}

// Opened is a file the user chose.
type Opened struct {
	Name   string `json:"name"`
	Text   string `json:"text"`
	Source string `json:"source"` // design or ddl
	Format string `json:"format"` // of a design
}

// OpenFile asks for a design or SQL file and reads it.
func (a *App) OpenFile() (*Opened, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Open a design or SQL file",
		Filters: []runtime.FileFilter{
			{DisplayName: "Designs and SQL (*.dbml, *.mmd, *.md, *.prisma, *.d2, *.sql, *.ddl)",
				Pattern: "*.dbml;*.mmd;*.mermaid;*.md;*.prisma;*.d2;*.sql;*.ddl"},
			{DisplayName: "All files", Pattern: "*"},
		},
	})
	if err != nil || path == "" {
		return nil, err
	}
	return readFile(path)
}

func readFile(path string) (*Opened, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > int64(limits.MaxDDLBytes) {
		return nil, fmt.Errorf("%s is larger than %d MB", filepath.Base(path), limits.MaxDDLBytes>>20)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	o := &Opened{Name: filepath.Base(path), Text: string(b), Source: "ddl"}
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".sql", ".ddl":
	default:
		if f := design.Detect(path, o.Text); f != "" {
			o.Source, o.Format = "design", f
		}
	}
	return o, nil
}

// ChooseSQLite asks for a SQLite database file and returns its URL (file:...), or "".
func (a *App) ChooseSQLite() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose a SQLite database",
		Filters: []runtime.FileFilter{
			{DisplayName: "SQLite (*.db, *.sqlite, *.sqlite3)", Pattern: "*.db;*.sqlite;*.sqlite3"},
			{DisplayName: "All files", Pattern: "*"},
		},
	})
	if err != nil || path == "" {
		return "", err
	}
	return "file:" + filepath.ToSlash(path), nil
}

// SaveFiles asks for a folder and writes the files there (and schema.sql when ddl is given).
// It returns the folder, or "" when the user cancelled.
func (a *App) SaveFiles(files []codegenapi.File, ddl string) (string, error) {
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose the folder for the generated files", CanCreateDirectories: true})
	if err != nil || dir == "" {
		return "", err
	}
	all := make(map[string]string, len(files)+1)
	for _, f := range files {
		all[f.Path] = f.Content
	}
	if ddl != "" {
		all["schema.sql"] = ddl
	}
	return dir, writeAll(dir, all)
}

// SaveDDL asks for a file name and writes the DDL.
func (a *App) SaveDDL(ddl, database string) (string, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "Save the DDL", DefaultFilename: "schema." + database + ".sql",
		Filters: []runtime.FileFilter{{DisplayName: "SQL (*.sql)", Pattern: "*.sql"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	return path, os.WriteFile(path, []byte(ddl), 0o644)
}

// SaveMigrations writes the PostgreSQL files of dbEngine migrations of a design into a folder.
func (a *App) SaveMigrations(text, format string) (string, error) {
	if format == "" {
		format = design.Detect("", text)
	}
	m, err := design.Parse(format, text)
	if err != nil {
		return "", err
	}
	files, err := m.MigrationFiles()
	if err != nil {
		return "", err
	}
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose the cfg/DB folder of the project", CanCreateDirectories: true})
	if err != nil || dir == "" {
		return "", err
	}
	return dir, writeAll(dir, files)
}

// OpenURL opens a link in the browser.
func (a *App) OpenURL(url string) {
	if strings.HasPrefix(url, "https://") {
		runtime.BrowserOpenURL(a.ctx, url)
	}
}

// writeAll writes files under dir, refusing names that leave it.
func writeAll(dir string, files map[string]string) error {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	base := filepath.Clean(dir)
	for _, name := range names {
		path := filepath.Join(base, filepath.FromSlash(name))
		if rel, err := filepath.Rel(base, path); err != nil || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("file %s is outside %s", name, dir)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(files[name]), 0o644); err != nil {
			return err
		}
	}
	return nil
}
