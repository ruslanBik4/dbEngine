// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command migrations shows declarative migrations: the schema lives in DDL files,
// and dbEngine.NewDB brings the database to match them on every start.
//
// It applies v1/DB, prints the orders table, applies v2/DB (the edited files)
// and prints it again, so you can see what was added, altered and refused.
// Run it again with "-keep -versions v2" to see that an up-to-date database
// is left untouched.
//
//	cd examples/migrations
//	DATABASE_URL=postgres://postgres:postgres@localhost:5432/dbengine?sslmode=disable go run .
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/psql"
)

var (
	fKeep     = flag.Bool("keep", false, "keep existing objects (by default the example drops them first)")
	fVersions = flag.String("versions", "v1,v2", "comma separated folders to apply in order")
)

func main() {
	flag.Parse()

	ctx := context.Background()
	if !*fKeep {
		if err := reset(ctx); err != nil {
			log.Fatal(err)
		}
	}

	for version := range strings.SplitSeq(*fVersions, ",") {
		fmt.Printf("\n===== applying %s/DB =====\n", version)
		db, err := open(ctx, filepath.Join(version, "DB"))
		if err != nil {
			log.Fatal(err)
		}

		if err := describe(ctx, db); err != nil {
			log.Fatal(err)
		}
	}
}

// open is all an application needs: on start the database follows the DDL files in path.
func open(ctx context.Context, path string) (*dbEngine.DB, error) {
	cfg := dbEngine.CfgDB{
		Url:       os.Getenv("DATABASE_URL"),
		GetSchema: &struct{}{},
		PathCfg:   &path,
	}

	return dbEngine.NewDB(context.WithValue(ctx, dbEngine.DB_SETTING, cfg), psql.NewConn(nil, nil, nil))
}

func describe(ctx context.Context, db *dbEngine.DB) error {
	orders, ok := db.Tables["orders"]
	if !ok {
		return fmt.Errorf("table orders is missing")
	}

	fmt.Println("orders:")
	for _, col := range orders.Columns() {
		fmt.Printf("  %-12s %-28s nullable=%-5v default=%v\n", col.Name(), col.Type(), col.IsNullable(), col.Default())
	}

	if t, ok := db.Types["order_status"]; ok {
		fmt.Println("order_status values:", t.Enumerates)
	}

	rows, err := db.Conn.SelectToMaps(ctx, "SELECT id, notes, labels FROM orders ORDER BY id")
	if err != nil {
		return err
	}
	fmt.Println("orders data:", rows)

	rows, err = db.Conn.SelectToMaps(ctx, "SELECT * FROM customer_totals ORDER BY id")
	if err != nil {
		return err
	}
	fmt.Println("customer_totals:", rows)

	return nil
}

func reset(ctx context.Context) error {
	conn := psql.NewConn(nil, nil, nil)
	if err := conn.InitConn(ctx, os.Getenv("DATABASE_URL")); err != nil {
		return err
	}
	defer conn.Close()

	return conn.ExecDDL(ctx, `DROP VIEW IF EXISTS customer_totals;
		DROP FUNCTION IF EXISTS order_count(integer);
		DROP TABLE IF EXISTS orders, customers;
		DROP TYPE IF EXISTS order_status`)
}
