// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command codegen uses the typed package that cmd/generate_db generated into ./db
// from cfg/DB (the users table and the users_older_than function).
//
// Regenerate the package after changing cfg/DB:
//
//	cd examples/codegen
//	go run ../../cmd/generate_db -src_path cfg -dst_path ./db
//	go run .
//
// or "go generate" in this folder, which runs the same generator command.
package main

//go:generate go run ../../cmd/generate_db -src_path cfg -dst_path ./db

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/examples/codegen/db"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	cfg := dbEngine.CfgDB{
		Url:       os.Getenv("DATABASE_URL"),
		GetSchema: &struct{}{},
		PathCfg:   new("cfg/DB"),
	}

	// db.NewDatabase registers the custom types of the schema on every connection.
	database, err := db.NewDatabase(context.WithValue(ctx, dbEngine.DB_SETTING, cfg), nil, nil)
	if err != nil {
		return err
	}

	users, err := database.NewUsers(ctx)
	if err != nil {
		return err
	}

	if err := database.Conn.ExecDDL(ctx, "TRUNCATE users RESTART IDENTITY"); err != nil {
		return err
	}

	// Insert without options writes every non-serial column of users.Record.
	for _, r := range []struct {
		name, email string
		age         int32
	}{{"Ann", "ann@example.com", 34}, {"Bob", "bob@example.com", 17}, {"Eve", "eve@example.com", 41}} {
		users.Record = db.NewUsersFields()
		users.Record.Name = r.name
		users.Record.Email = r.email
		users.Record.Age.Int32, users.Record.Age.Valid = r.age, true
		users.Record.Tags = []string{}
		users.Record.CreatedAt.Time, users.Record.CreatedAt.Valid = time.Now(), true

		id, err := users.Insert(ctx)
		if err != nil {
			return fmt.Errorf("insert %s: %w", r.name, err)
		}
		fmt.Println("inserted", r.name, "id", id)
	}

	// SelectAll returns typed records; options are the usual dbEngine ones.
	all, err := users.SelectAll(ctx, dbEngine.OrderBy("name"))
	if err != nil {
		return err
	}
	for _, u := range all {
		fmt.Printf("user %d: %s <%s> age %d\n", u.Id, u.Name, u.Email, u.Age.Int32)
	}

	// A PL/pgSQL function becomes typed Database methods.
	return database.UsersOlderThanEach(ctx,
		func(r *db.UsersOlderThanRowScanner) error {
			fmt.Printf("older than 18: %v\n", *r)
			return nil
		},
		18,
	)
}
