// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command initdb creates the SQLite database of the example (used by go generate).
package main

import (
	"context"
	"flag"
	"log"

	"github.com/ruslanBik4/dbEngine/examples/codegen-sqlite/schema"
)

func main() {
	file := flag.String("db", "shop.db", "SQLite file")
	flag.Parse()

	if err := schema.Apply(context.Background(), "file:"+*file); err != nil {
		log.Fatal(err)
	}
}
