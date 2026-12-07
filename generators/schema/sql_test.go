// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package schema

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

func usersTable() Table {
	id := Column{Name: "id", Type: Int64, Primary: true, AutoIncrement: true}
	email := Column{Name: "email", Type: Text}
	t := Table{
		Name: "users",
		Columns: []Column{id, {Name: "name", Type: Text}, email,
			{Name: "status", Type: Text, Cast: "user_status"}, {Name: "order", Type: Int32, Nullable: true}},
		Primary: []Column{id},
	}
	t.AutoIncrement = &t.Columns[0]
	t.Conflict = []Column{email}

	return t
}

func TestSQL(t *testing.T) {
	dollar := func(_ Column, i int) string { return "$" + strconv.Itoa(i) }
	question := func(Column, int) string { return "?" }
	named := func(c Column, _ int) string { return ":" + c.Name }

	pg := (&Schema{Driver: Postgres}).SQL(usersTable(), dollar)
	assert.Equal(t, `SELECT id, name, email, CAST(status AS text) AS status, "order" FROM users`, pg.Select)
	assert.Equal(t, `SELECT id, name, email, CAST(status AS text) AS status, "order" FROM users WHERE id = $1`, pg.Find.SQL)
	assert.Equal(t, `INSERT INTO users (name, email, status, "order") VALUES ($1, $2, CAST($3 AS user_status), $4)`, pg.Insert.SQL)
	assert.Equal(t, `UPDATE users SET name = $1, email = $2, status = CAST($3 AS user_status), "order" = $4 WHERE id = $5`, pg.Update.SQL)
	assert.Equal(t, []string{"name", "email", "status", "order", "id"}, names(pg.Update.Args))
	assert.Equal(t, `INSERT INTO users (name, email, status, "order") VALUES ($1, $2, CAST($3 AS user_status), $4)`+
		` ON CONFLICT (email) DO UPDATE SET name = EXCLUDED.name, status = EXCLUDED.status, "order" = EXCLUDED."order"`, pg.Upsert.SQL)
	assert.Equal(t, `DELETE FROM users WHERE id = $1`, pg.Delete.SQL)

	my := (&Schema{Driver: MySQL}).SQL(usersTable(), question)
	assert.Equal(t, "INSERT INTO users (name, email, status, `order`) VALUES (?, ?, CAST(? AS user_status), ?)"+
		" ON DUPLICATE KEY UPDATE name = VALUES(name), status = VALUES(status), `order` = VALUES(`order`)", my.Upsert.SQL)

	ora := (&Schema{Driver: Oracle}).SQL(usersTable(), named)
	assert.Equal(t, `MERGE INTO users t USING (SELECT :name AS name, :email AS email, CAST(:status AS user_status) AS status, `+
		`:order AS "ORDER" FROM dual) s ON (t.email = s.email) WHEN MATCHED THEN UPDATE SET t.name = s.name, `+
		`t.status = s.status, t."ORDER" = s."ORDER" WHEN NOT MATCHED THEN INSERT (name, email, status, "ORDER") `+
		`VALUES (s.name, s.email, s.status, s."ORDER")`, ora.Upsert.SQL)

	view := usersTable()
	view.View = true
	v := (&Schema{Driver: SQLite}).SQL(view, question)
	assert.NotEmpty(t, v.Select)
	assert.Empty(t, v.Insert.SQL)
}

func names(cols []Column) []string {
	res := make([]string, len(cols))
	for i, c := range cols {
		res[i] = c.Name
	}

	return res
}
