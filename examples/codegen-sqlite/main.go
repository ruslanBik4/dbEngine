// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command codegen-sqlite uses the typed package that cmd/generate_db wrote into
// ./db from a SQLite database. No server is needed:
//
//	cd examples/codegen-sqlite
//	go run .            # creates shop.db from schema/schema.sql and works with it
//	go generate         # rebuild ./db after changing schema/schema.sql
package main

//go:generate go run ./initdb -db shop.db
//go:generate go run ../../cmd/generate_db -driver sqlite -db_url file:shop.db -src_path . -dst_path ./db

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/examples/codegen-sqlite/db"
	"github.com/ruslanBik4/dbEngine/examples/codegen-sqlite/schema"
)

var fDB = flag.String("db", "shop.db", "SQLite file")

func main() {
	flag.Parse()
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	url := "file:" + *fDB
	if err := schema.Apply(ctx, url); err != nil {
		return err
	}

	cfg := dbEngine.CfgDB{Url: url, GetSchema: &struct{}{}}
	database, err := db.NewDatabase(context.WithValue(ctx, dbEngine.DB_SETTING, cfg))
	if err != nil {
		return err
	}

	customers, err := database.NewCustomers(ctx)
	if err != nil {
		return err
	}
	orders, err := database.NewOrders(ctx)
	if err != nil {
		return err
	}

	// Without options Insert and Upsert write Record.
	customers.Record = db.NewCustomersFields()
	customers.Record.Name = "Ann"
	customers.Record.Email = "ann@example.com"
	customers.Record.Vip = true
	customers.Record.CreatedAt = time.Now().UTC()
	if _, err := customers.Upsert(ctx); err != nil { // email is unique: running again updates Ann
		return err
	}

	found, err := customers.SelectAll(ctx, dbEngine.Where("email"), dbEngine.Args("ann@example.com"))
	if err != nil {
		return err
	}
	annID := found[0].Id

	for _, total := range []float64{19.90, 145.00} {
		orders.Record = db.NewOrdersFields()
		orders.Record.CustomerId = annID
		orders.Record.Total = total
		if total > 100 {
			orders.Record.Note.String, orders.Record.Note.Valid = "gift wrap", true
		}
		if _, err := orders.Insert(ctx); err != nil {
			return err
		}
	}

	// Typed results; options are the usual dbEngine ones.
	big, err := orders.SelectAll(ctx, dbEngine.Where(">total"), dbEngine.Args(100), dbEngine.OrderBy("id desc"))
	if err != nil {
		return err
	}
	for _, o := range big {
		fmt.Printf("order %d of customer %d: %.2f, note %q, shipped %v\n",
			o.Id, o.CustomerId, o.Total, o.Note.String, o.ShippedAt.Valid)
	}

	// Update without options saves Record by its primary key.
	o := big[0]
	orders.Record = o
	o.ShippedAt.Time, o.ShippedAt.Valid = time.Now().UTC(), true
	if _, err := orders.Update(ctx); err != nil {
		return err
	}
	fmt.Println("order", o.Id, "shipped")

	return nil
}
