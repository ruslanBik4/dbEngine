// Copyright 2020 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command generate_db reads a PostgreSQL schema and generates a typed Go package
// (one file per table plus database.go) with the generators/go package.
//
// Usage:
//
//	go run github.com/ruslanBik4/dbEngine/cmd/generate_db \
//		-db_url "postgres://user:pass@localhost:5432/app?sslmode=disable" \
//		-src_path cfg -dst_path ./db
//
// -driver selects the database: postgres (default), mysql (also MariaDB),
// sqlite or oracle. Each one gets its own flavor of generated code.
//
// For PostgreSQL, when -src_path contains a DB folder (cfg/DB/table,
// cfg/DB/view, ...) its DDL files are applied to the database first, exactly
// as dbEngine.NewDB does. Use -read_only to print the schema without migrating
// or generating anything.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	pkgerrors "github.com/pkg/errors"

	"github.com/ruslanBik4/gotools/typesExt"
	"github.com/ruslanBik4/logs"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/mysql"
	"github.com/ruslanBik4/dbEngine/dbEngine/oracle"
	"github.com/ruslanBik4/dbEngine/dbEngine/psql"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqlite"
	_go "github.com/ruslanBik4/dbEngine/generators/go"
)

var (
	fDriver    = flag.String("driver", "postgres", "database: postgres, mysql, sqlite or oracle")
	fDbURL     = flag.String("db_url", os.Getenv("DATABASE_URL"), "connection URL (default $DATABASE_URL; for postgres empty means PG* environment variables)")
	fDstPath   = flag.String("dst_path", "./db", "directory for generated files (overrides 'dst' from creator.yaml)")
	fCfgPath   = flag.String("src_path", "cfg", "directory with creator.yaml and the DB folder of DDL files")
	fOnlyShow  = flag.Bool("read_only", false, "only print DB schema: no migrations, no code generation")
	fLang      = flag.String("lang", "go", "language of the generated code: go, csharp, rust, kotlin, cpp, python or proto")
	fPackage   = flag.String("package", "", "namespace/package of the generated code (csharp, kotlin, cpp); default: last folder of -dst_path; protobuf package for proto (default db.v1)")
	fTransport = flag.String("transport", "grpc", "proto: server transport, grpc (grpc-go) or connect (connect-go)")
	fModule    = flag.String("module", "", "proto: Go module path of the generated server (default example.com/<database>)")
)

func main() {
	flag.Parse()

	if err := run(); err != nil {
		logs.ErrorLog(err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := loadCreatorCfg(path.Join(*fCfgPath, "creator.yaml"))
	if err != nil {
		return err
	}

	cfgDB := dbEngine.CfgDB{
		Url:       *fDbURL,
		GetSchema: &struct{}{},
		Excluded:  cfg.Excluded,
		Included:  cfg.Included,
	}
	conn, err := newConn(*fDriver)
	if err != nil {
		return err
	}

	if migrations := path.Join(*fCfgPath, "DB"); !*fOnlyShow && isDir(migrations) {
		if *fDriver == "postgres" {
			cfgDB.PathCfg = &migrations
		} else {
			logs.StatusLog("%s: DDL migrations are PostgreSQL only, folder %s is not applied", *fDriver, migrations)
		}
	}

	ctx := context.WithValue(context.Background(), dbEngine.DB_SETTING, cfgDB)
	db, err := dbEngine.NewDB(ctx, conn)
	if err != nil {
		return pkgerrors.Wrap(err, "dbEngine.NewDB")
	}

	if *fOnlyShow {
		printTables(db)
		printRoutines(db)
		return nil
	}

	if cfg.Dst == "" || isFlagSet("dst_path") {
		cfg.Dst = *fDstPath
	}

	if *fLang != "go" {
		return generateOther(db, cfg.Dst)
	}

	creator, err := _go.NewCreator(db, cfg)
	if err != nil {
		return pkgerrors.Wrap(err, "NewCreator")
	}

	if err := creator.MakeInterfaceDB(); err != nil {
		return pkgerrors.Wrap(err, "make DB interface")
	}

	for name, table := range db.Tables {
		if err := creator.MakeStruct(table); err != nil {
			logs.ErrorLog(pkgerrors.Wrap(err, "makeStruct - "+name))
		}
	}

	logs.StatusLog("generated %d tables into %s", len(db.Tables), cfg.Dst)

	return nil
}

func newConn(driver string) (dbEngine.Connection, error) {
	switch driver {
	case "postgres", "postgresql":
		return psql.NewConn(nil, nil, nil), nil
	case "mysql", "mariadb":
		return mysql.NewConn(), nil
	case "sqlite", "sqlite3":
		return sqlite.NewConn(), nil
	case "oracle":
		return oracle.NewConn(), nil
	default:
		return nil, fmt.Errorf("unknown -driver %q: use postgres, mysql, sqlite or oracle", driver)
	}
}

// loadCreatorCfg reads creator.yaml; a missing file means default settings.
func loadCreatorCfg(name string) (*_go.CfgCreator, error) {
	if _, err := os.Stat(name); errors.Is(err, fs.ErrNotExist) {
		return &_go.CfgCreator{}, nil
	}

	cfg, err := _go.LoadCfg(name)
	if err != nil {
		return nil, pkgerrors.Wrap(err, "load "+name)
	}
	if cfg == nil { // empty yaml file
		cfg = &_go.CfgCreator{}
	}

	return cfg, nil
}

func isDir(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.IsDir()
}

func isFlagSet(name string) (found bool) {
	flag.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})

	return
}

func printTables(db *dbEngine.DB) {
	logs.StatusLog("list tables:")
	for key, table := range db.Tables {
		logs.StatusLog(key, table.Name())
		for _, col := range table.Columns() {
			logs.StatusLog("%s %s %s %v", col.Name(), col.Type(), typesExt.StringTypeKinds(col.BasicType()), col.Default())
		}
	}
}

func printRoutines(db *dbEngine.DB) {
	logs.StatusLog("list routines:")
	for key, r := range db.Routines {
		var params strings.Builder
		params.WriteString("params: ")
		for _, param := range r.Params() {
			_, _ = fmt.Fprintf(&params, "%s %s %s\n", param.Name(), param.Type(), typesExt.StringTypeKinds(param.BasicType()))
		}
		logs.StatusLog(key, r.Name(), params.String())
		if rr := r.Overlay(); rr != nil {
			var params strings.Builder
			params.WriteString("columns:")
			for _, param := range rr.Params() {
				_, _ = fmt.Fprintf(&params, "%s %s %s\n", param.Name(), param.Type(), typesExt.StringTypeKinds(param.BasicType()))
			}
			logs.StatusLog("Overlay", key, rr.Name(), params.String())
		}
	}
}
