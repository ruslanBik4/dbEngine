// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dbEngine

import "testing"

func TestDefaultOf(t *testing.T) {
	for define, want := range map[string]string{
		"integer":                                      "",
		"integer DEFAULT 1":                            "1",
		"smallint DEFAULT 1 NOT NULL":                  "1",
		"boolean default false not null":               "false",
		"timestamp DEFAULT CURRENT_TIMESTAMP NOT NULL": "CURRENT_TIMESTAMP",
		"text DEFAULT 'not null' NOT NULL":             "'not null'",
		"varchar(10) DEFAULT 'a'::varchar UNIQUE":      "'a'::varchar",
		"numeric(10,2) DEFAULT 0 CHECK (x > 0)":        "0",
		"integer NOT NULL DEFAULT 5":                   "5",
		"text DEFAULT 'x' COLLATE \"C\"":               "'x'",
	} {
		if got := DefaultOf(define); got != want {
			t.Errorf("DefaultOf(%q) = %q, want %q", define, got, want)
		}
	}
}

func TestQuoteName(t *testing.T) {
	for name, want := range map[string]string{
		"users": "users", "user": `"user"`, "User": `"User"`, "order_items": "order_items",
		"full name": `"full name"`, `"x"`: `"x"`,
	} {
		if got := QuoteName(name); got != want {
			t.Errorf("QuoteName(%q) = %s, want %s", name, got, want)
		}
	}
}
