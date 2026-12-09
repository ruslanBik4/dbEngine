// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package livedb

import (
	"context"
	"strings"
	"testing"
)

func TestDriverOf(t *testing.T) {
	for url, want := range map[string]string{
		"postgres://u@h/db": "postgres", "postgresql://h/db": "postgres", "mysql://u:p@h/db": "mysql",
		"u:p@tcp(h:3306)/db": "mysql", "file:app.db": "sqlite", "data/app.sqlite3": "sqlite",
		"oracle://u:p@h:1521/svc": "oracle", "http://x": "",
	} {
		if got := DriverOf(url); got != want {
			t.Errorf("DriverOf(%s) = %q, want %q", url, got, want)
		}
	}
}

func TestRedact(t *testing.T) {
	if got := Redact("mysql://root:secret@h:3306/db"); got != "mysql://root:***@h:3306/db" {
		t.Error(got)
	}
	if got := Redact("file:app.db"); got != "file:app.db" {
		t.Error(got)
	}
}

func TestUnknown(t *testing.T) {
	if _, err := ReadSchema(context.Background(), "", "http://x"); err == nil || !strings.Contains(err.Error(), "cannot tell") {
		t.Errorf("unknown URL: %v", err)
	}
}
