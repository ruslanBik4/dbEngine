// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package design_test

import (
	"fmt"

	"github.com/ruslanBik4/dbEngine/generators/design"
	"github.com/ruslanBik4/dbEngine/generators/schema"
)

func Example() {
	m, err := design.Parse(design.Mermaid, `erDiagram
    USERS ||--o{ ORDERS : places
    USERS {
        int id PK
        varchar(255) email UK
    }
    ORDERS {
        bigint id PK
        decimal(10,2) total
    }`)
	if err != nil {
		panic(err)
	}
	ddl, err := m.DDL(schema.MySQL)
	if err != nil {
		panic(err)
	}
	fmt.Print(ddl)
	// Output:
	// CREATE TABLE users (
	//     id int NOT NULL AUTO_INCREMENT PRIMARY KEY,
	//     email varchar(255) UNIQUE
	// );
	//
	// CREATE TABLE orders (
	//     id bigint NOT NULL AUTO_INCREMENT PRIMARY KEY,
	//     total decimal(10,2),
	//     user_id int NOT NULL,
	//     CONSTRAINT orders_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id)
	// );
}
