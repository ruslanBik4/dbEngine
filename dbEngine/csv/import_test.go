// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package csv

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

func usersTable() dbEngine.Table {
	return dbEngine.NewTableString("users", "", []dbEngine.Column{
		dbEngine.NewStringColumn("name", "", true),
		dbEngine.NewStringColumn("email", "", true),
		dbEngine.NewNumberColumn("age", "", false),
	}, nil, nil)
}

func TestNewCsvRows_delimiter(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		comma      rune
		columns    []string
	}{
		{"comma", "name,email,age\nAnn,a@b.c,3\n", ',', []string{"name", "email", "age"}},
		{"comma, part of columns", "name,email\nAnn,a@b.c\n", ',', []string{"name", "email"}},
		{"semicolon", "name;email;age\nAnn;a@b.c;3\n", ';', []string{"name", "email", "age"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := NewCsvRows(strings.NewReader(tc.data), usersTable())
			require.NoError(t, err)
			assert.Equal(t, tc.comma, r.Comma)
			assert.Equal(t, tc.columns, r.Columns)
		})
	}
}

func TestNewCsvRows_wrongColumn(t *testing.T) {
	_, err := NewCsvRows(strings.NewReader("name,password\nAnn,x\n"), usersTable())
	assert.ErrorIs(t, err, ErrWrongColumnName)
}
