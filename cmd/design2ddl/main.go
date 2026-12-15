// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command design2ddl turns a database design written in DBML (dbdiagram.io),
// Mermaid erDiagram, Prisma schema or D2 sql_table shapes into CREATE TABLE DDL
// for PostgreSQL, MySQL/MariaDB, SQLite or Oracle.
//
//	design2ddl shop.dbml                       # DDL for the database the design names, else PostgreSQL
//	design2ddl -driver mysql shop.prisma       # DDL for MySQL
//	design2ddl -driver all -out ddl shop.mmd   # ddl/shop.postgres.sql, ddl/shop.mysql.sql ...
//	design2ddl -migrations cfg/DB shop.d2      # cfg/DB/table/*.ddl for dbEngine migrations
//	cat README.md | design2ddl -format mermaid -
//
// Then create the database from the DDL and generate code with generate_db.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ruslanBik4/dbEngine/generators/design"
	"github.com/ruslanBik4/dbEngine/generators/schema"
)

var (
	fFormat     = flag.String("format", "", "dbml, mermaid, prisma, d2, drawio, plantuml or openapi; found from the file name or the text when empty")
	fDriver     = flag.String("driver", "", "postgres, mysql, sqlite, oracle or all; the database the design names when empty, else postgres")
	fOut        = flag.String("out", "", "file for the DDL (a folder with -driver all); standard output when empty")
	fMigrations = flag.String("migrations", "", "folder to write PostgreSQL files for dbEngine migrations: <folder>/types/*.ddl, <folder>/table/*.ddl")
)

func main() {
	flag.Usage = func() {
		//goland:noinspection GoUnhandledErrorResult
		fmt.Fprintf(flag.CommandLine.Output(), "usage: design2ddl [flags] <design file | ->\n\n") //nolint:errcheck
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0)); err != nil {
		//goland:noinspection GoUnhandledErrorResult
		fmt.Fprintln(os.Stderr, "design2ddl:", err) //nolint:errcheck
		os.Exit(1)
	}
}

func run(file string) error {
	var (
		src []byte
		err error
	)
	if file == "-" {
		src, err = io.ReadAll(os.Stdin)
	} else {
		src, err = os.ReadFile(file)
	}
	if err != nil {
		return err
	}

	format := *fFormat
	if format == "" {
		if format = design.Detect(file, string(src)); format == "" {
			return fmt.Errorf("cannot tell the format of %s: use -format dbml, mermaid, prisma, d2, drawio, plantuml or openapi", file)
		}
	}
	m, err := design.Parse(format, string(src))
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}

	if *fMigrations != "" {
		return writeMigrations(m, *fMigrations)
	}

	driver := strings.ToLower(*fDriver)
	switch driver {
	case "":
		if driver = design.Driver(m.Database); driver == "" {
			driver = schema.Postgres
		}
	case "all":
		return writeAll(m, file)
	case "postgresql", "pg":
		driver = schema.Postgres
	case "mariadb":
		driver = schema.MySQL
	}
	ddl, err := m.DDL(driver)
	if err != nil {
		return err
	}
	if *fOut == "" {
		_, err = os.Stdout.WriteString(ddl)
		return err
	}
	if err := os.WriteFile(*fOut, []byte(ddl), 0o644); err != nil {
		return err
	}
	//goland:noinspection GoUnhandledErrorResult
	fmt.Fprintf(os.Stderr, "%s: %d tables for %s in %s\n", file, len(m.Tables), driver, *fOut) //nolint:errcheck

	return nil
}

func writeAll(m *design.Model, file string) error {
	dir := *fOut
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	if file == "-" {
		base = "design"
	}
	for _, driver := range design.Drivers {
		ddl, err := m.DDL(driver)
		if err != nil {
			return err
		}
		name := filepath.Join(dir, base+"."+driver+".sql")
		if err := os.WriteFile(name, []byte(ddl), 0o644); err != nil {
			return err
		}
		//goland:noinspection GoUnhandledErrorResult
		fmt.Fprintln(os.Stderr, "wrote", name) //nolint:errcheck
	}

	return nil
}

func writeMigrations(m *design.Model, dir string) error {
	files, err := m.MigrationFiles()
	if err != nil {
		return err
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(files[name]), 0o644); err != nil {
			return err
		}
	}
	//goland:noinspection GoUnhandledErrorResult
	fmt.Fprintf(os.Stderr, "wrote %d files to %s: start dbEngine with CfgDB.PathCfg = %q\n", len(names), dir, dir) //nolint:errcheck

	return nil
}
