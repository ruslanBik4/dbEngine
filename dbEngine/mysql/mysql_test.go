// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mysql_test

import (
	"os"
	"testing"

	"github.com/ruslanBik4/dbEngine/dbEngine/mysql"
	"github.com/ruslanBik4/dbEngine/dbEngine/sqldb/sqldbtest"
)

// MYSQL_URL=mysql://root:root@localhost:3306/dbengine go test ./dbEngine/mysql/
// MariaDB works with the same package and test.
func TestMySQL(t *testing.T) {
	url := os.Getenv("MYSQL_URL")
	if url == "" {
		t.Skip("MYSQL_URL is not set")
	}

	sqldbtest.Run(t, sqldbtest.Setup{
		URL:  url,
		Conn: mysql.NewConn,
		Create: []string{`CREATE TABLE it_users (
			id    INT AUTO_INCREMENT PRIMARY KEY,
			name  VARCHAR(100) NOT NULL,
			email VARCHAR(100) NOT NULL,
			age   INT,
			born  DATE,
			UNIQUE KEY it_users_email (email)
		) DEFAULT CHARSET = utf8mb4`},
		Drop: "DROP TABLE IF EXISTS it_users",
	})
}
