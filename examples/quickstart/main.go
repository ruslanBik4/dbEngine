// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command quickstart shows the everyday dbEngine workflow:
// apply the DDL files from cfg/DB, then insert, update, upsert, select and delete rows.
//
//	docker compose up -d          # from the repository root
//	cd examples/quickstart
//	DATABASE_URL=postgres://postgres:postgres@localhost:5432/dbengine?sslmode=disable go run .
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/psql"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	// 1. Connect, sync cfg/DB/**/*.ddl into the database and read its schema.
	cfg := dbEngine.CfgDB{
		Url:       os.Getenv("DATABASE_URL"), // "" => PGHOST, PGUSER, ... variables
		GetSchema: &struct{}{},
		PathCfg:   new("cfg/DB"),
	}
	db, err := dbEngine.NewDB(context.WithValue(ctx, dbEngine.DB_SETTING, cfg), psql.NewConn(nil, nil, nil))
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}

	users, ok := db.Tables["users"]
	if !ok {
		return errors.New("table users was not created, check the log above")
	}

	// Start from a clean table so the program can be run again.
	if err := db.Conn.ExecDDL(ctx, "TRUNCATE users RESTART IDENTITY"); err != nil {
		return err
	}

	// 2. Insert returns the new id for tables with a serial primary key.
	for _, u := range []struct {
		name, email string
		age         int
	}{
		{"Ann", "ann@example.com", 34},
		{"Bob", "bob@example.com", 17},
		{"Eve", "eve@example.com", 41},
	} {
		id, err := users.Insert(ctx,
			dbEngine.Columns("name", "email", "age"),
			dbEngine.Values(u.name, u.email, u.age),
		)
		if err != nil {
			return fmt.Errorf("insert %s: %w", u.name, err)
		}
		fmt.Printf("inserted %s with id %d\n", u.name, id)
	}

	// 3. Update: values go to Columns first, then to Where.
	n, err := users.Update(ctx,
		dbEngine.Columns("tags"),
		dbEngine.Where("email"),
		dbEngine.Values([]string{"admin", "beta"}, "ann@example.com"),
	)
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}
	fmt.Println("updated rows:", n)

	// 4. Upsert: the conflict target comes from the primary key or the first unique index (email here).
	if _, err := users.Upsert(ctx,
		dbEngine.Columns("name", "email", "age"),
		dbEngine.Values("Bob Smith", "bob@example.com", 18),
	); err != nil {
		return fmt.Errorf("upsert: %w", err)
	}

	// 5. Select into callback values; column names are checked against the schema.
	fmt.Println("adults:")
	err = users.SelectAndRunEach(ctx,
		func(values []any, _ []dbEngine.Column) error {
			fmt.Printf("  %v %v (%v) %v\n", values[0], values[1], values[2], values[3])
			return nil
		},
		dbEngine.ColumnsForSelect("id", "name", "age", "tags"),
		dbEngine.WhereForSelect(">=age"),
		dbEngine.ArgsForSelect(18),
		dbEngine.OrderBy("name"),
	)
	if err != nil {
		return fmt.Errorf("select: %w", err)
	}

	// 6. Scan into your own struct by implementing dbEngine.RowScanner.
	u := &user{}
	if err := users.SelectOneAndScan(ctx, u,
		dbEngine.ColumnsForSelect("id", "name", "email"),
		dbEngine.WhereForSelect("~email"),
		dbEngine.ArgsForSelect("^eve@"),
	); err != nil {
		return fmt.Errorf("select one: %w", err)
	}
	fmt.Printf("found: %+v\n", *u)

	// 7. Hand-written SQL is still available through the connection.
	rows, err := db.Conn.SelectToMaps(ctx, "SELECT name, cardinality(tags) AS tags FROM users ORDER BY id")
	if err != nil {
		return err
	}
	fmt.Println("raw sql:", rows)

	// 8. A typo in a column name fails before any SQL reaches the server.
	_, err = users.Delete(ctx, dbEngine.Where("emial"), dbEngine.Args("x"))
	fmt.Println("expected error:", err)

	n, err = users.Delete(ctx, dbEngine.Where("<age"), dbEngine.Args(18))
	if err != nil {
		return fmt.Errorf("delete: %w", err)
	}
	fmt.Println("deleted minors:", n)

	return nil
}

// user receives selected columns; GetFields returns a pointer for each of them.
type user struct {
	ID    int32
	Name  string
	Email string
}

func (u *user) GetFields(columns []dbEngine.Column) []any {
	fields := make([]any, len(columns))
	for i, col := range columns {
		switch col.Name() {
		case "id":
			fields[i] = &u.ID
		case "name":
			fields[i] = &u.Name
		case "email":
			fields[i] = &u.Email
		}
	}

	return fields
}
