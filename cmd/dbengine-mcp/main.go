// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command dbengine-mcp is the dbEngine MCP server for AI assistants such as
// Claude Code. Over stdio it offers the tools
//
//   - design_to_ddl: DBML, Mermaid erDiagram, Prisma or D2 design → CREATE TABLE DDL
//     for PostgreSQL, MySQL/MariaDB, SQLite or Oracle, optionally as dbEngine migration files;
//   - preview: the tables, types and keys the code generators read from DDL, a design or a database;
//   - generate_code: C#, Rust, Kotlin, C++ or Python data-access code, returned or written into the project;
//   - read_schema: the tables of a live database (DATABASE_URL by default).
//
// Install and register it with Claude Code:
//
//	go install github.com/ruslanBik4/dbEngine/cmd/dbengine-mcp@latest
//	claude mcp add dbengine -- dbengine-mcp
//
// or install the dbengine plugin, which does both. Files are written only
// under the project folder (-root, by default CLAUDE_PROJECT_DIR or the
// working directory); -read_only turns writing off and -no_db database access.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/mysql"
	"github.com/ruslanBik4/dbEngine/dbEngine/oracle"
	"github.com/ruslanBik4/dbEngine/dbEngine/psql"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqlite"
	"github.com/ruslanBik4/dbEngine/generators/schema"
	"github.com/ruslanBik4/dbEngine/mcpserver"
	"github.com/ruslanBik4/logs"
)

// version is set by release builds: -ldflags "-X main.version=v1.2.25".
var version string

var (
	fRoot     = flag.String("root", "", "project folder the tools may write into; CLAUDE_PROJECT_DIR or the working directory when empty")
	fReadOnly = flag.Bool("read_only", false, "never write files: results are only returned")
	fNoDB     = flag.Bool("no_db", false, "do not connect to databases: no read_schema, no database_url")
	fHTTP     = flag.String("http", "", "serve Streamable HTTP on this address (such as 127.0.0.1:8765) instead of stdio")
	fVersion  = flag.Bool("version", false, "print the version and exit")
)

func main() {
	flag.Parse()
	version := buildVersion()
	if *fVersion {
		fmt.Println("dbengine-mcp", version)
		return
	}

	opt := mcpserver.Options{Version: version, DefaultURL: os.Getenv("DATABASE_URL")}
	if !*fReadOnly {
		opt.Root = *fRoot
		if opt.Root == "" {
			opt.Root = os.Getenv("CLAUDE_PROJECT_DIR")
		}
		if opt.Root == "" {
			opt.Root, _ = os.Getwd()
		}
	}
	if !*fNoDB {
		opt.ReadSchema = readSchema
	}
	server := mcpserver.New(opt)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *fHTTP != "" {
		fmt.Fprintf(os.Stderr, "dbengine-mcp %s: MCP over HTTP at http://%s/\n", version, *fHTTP)
		srv := &http.Server{Addr: *fHTTP, Handler: server}
		go func() {
			<-ctx.Done()
			_ = srv.Close()
		}()
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	// stdout carries the protocol: everything else that prints goes to stderr
	out, err := protocolOutput()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dbengine-mcp:", err)
		os.Exit(1)
	}
	logs.SetStatus(false)
	if err := server.ServeStdio(ctx, os.Stdin, out); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, "dbengine-mcp:", err)
		os.Exit(1)
	}
}

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

// readSchema connects to a live database and reads its tables.
func readSchema(ctx context.Context, driver, url string) (*schema.Schema, error) {
	var conn dbEngine.Connection
	switch driver {
	case schema.Postgres:
		conn = psql.NewConn(nil, nil, nil)
	case schema.MySQL:
		conn = mysql.NewConn()
	case schema.SQLite:
		conn = sqlite.NewConn()
	case schema.Oracle:
		conn = oracle.NewConn()
	default:
		return nil, fmt.Errorf("unknown database %q", driver)
	}
	cfg := dbEngine.CfgDB{Url: url, GetSchema: &struct{}{}}
	db, err := dbEngine.NewDB(context.WithValue(ctx, dbEngine.DB_SETTING, cfg), conn)
	if err != nil {
		return nil, err
	}
	if closer, ok := conn.(interface{ Close() }); ok {
		defer closer.Close()
	}

	return schema.FromDB(ctx, db, driver)
}
