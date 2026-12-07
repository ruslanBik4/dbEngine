// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package psql_test

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ruslanBik4/dbEngine/dbEngine"
	"github.com/ruslanBik4/dbEngine/dbEngine/psql"
)

// These examples need a running PostgreSQL, so they are compiled but not run by go test.
// See the examples folder of the repository for complete programs.

// Open a database, read its schema and query a table.
func Example() {
	cfg := dbEngine.CfgDB{
		Url:       os.Getenv("DATABASE_URL"), // "" means PG* environment variables
		GetSchema: &struct{}{},
	}
	ctx := context.WithValue(context.Background(), dbEngine.DB_SETTING, cfg)

	db, err := dbEngine.NewDB(ctx, psql.NewConn(nil, nil, nil))
	if err != nil {
		log.Fatal(err)
	}

	users, ok := db.Tables["users"]
	if !ok {
		log.Fatal("table users not found")
	}

	err = users.SelectAndRunEach(ctx,
		func(values []any, columns []dbEngine.Column) error {
			fmt.Println(values...)
			return nil
		},
		dbEngine.ColumnsForSelect("id", "name"),
		dbEngine.WhereForSelect(">=age"),
		dbEngine.ArgsForSelect(18),
	)
	if err != nil {
		log.Fatal(err)
	}
}

// Use Conn directly for hand-written SQL.
func ExampleConn_SelectToMaps() {
	ctx := context.Background()
	conn := psql.NewConn(nil, nil, nil)
	if err := conn.InitConn(ctx, os.Getenv("DATABASE_URL")); err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	rows, err := conn.SelectToMaps(ctx, "select id, name from users where age > $1 order by id", 18)
	if err != nil {
		log.Fatal(err)
	}

	for _, row := range rows {
		fmt.Println(row["id"], row["name"])
	}
}

// Scan rows into your own type: it only has to return pointers for the requested columns.
type user struct {
	ID   int32
	Name string
}

func (u *user) GetFields(columns []dbEngine.Column) []any {
	fields := make([]any, len(columns))
	for i, col := range columns {
		switch col.Name() {
		case "id":
			fields[i] = &u.ID
		case "name":
			fields[i] = &u.Name
		}
	}

	return fields
}

func ExampleTable_SelectAndScanEach() {
	ctx := context.Background()
	conn := psql.NewConn(nil, nil, nil)
	if err := conn.InitConn(ctx, os.Getenv("DATABASE_URL")); err != nil {
		log.Fatal(err)
	}

	users, err := conn.NewTableWithCheck(ctx, "users")
	if err != nil {
		log.Fatal(err)
	}

	u := &user{}
	err = users.SelectAndScanEach(ctx,
		func() error {
			fmt.Println(u.ID, u.Name)
			return nil
		},
		u,
		dbEngine.ColumnsForSelect("id", "name"),
		dbEngine.OrderBy("name"),
	)
	if err != nil {
		log.Fatal(err)
	}
}

// Receive NOTIFY messages: one goroutine per channel runs LISTEN.
func ExampleChannels() {
	conn := psql.NewConnWithOptions(
		psql.Channels("orders"),
		psql.ChannelHandler(func(_ *pgconn.PgConn, n *pgconn.Notification) {
			fmt.Printf("channel %s: %s\n", n.Channel, n.Payload)
		}),
		psql.NoticeHandler(psql.PrintNotice),
	)
	if err := conn.InitConn(context.Background(), os.Getenv("DATABASE_URL")); err != nil {
		log.Fatal(err)
	}
	// elsewhere: NOTIFY orders, 'order 42 paid'
}
