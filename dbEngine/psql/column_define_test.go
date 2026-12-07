// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package psql

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ruslanBik4/dbEngine/dbEngine"
)

func TestIsArrayDefine(t *testing.T) {
	for define, want := range map[string]bool{
		"jsonb not null default '[]'":   false,
		"jsonb":                         false,
		"jsonb[] not null default '{}'": true,
		"integer[]":                     true,
		"int[3] not null":               true,
		"integer array":                 true,
		"character varying[] not null default '{}'":       true,
		"character varying not null default '[a]'":        false,
		"text default array[]::text[]":                    false,
		"timestamp with time zone not null default now()": false,
		"citext[]            not null default '{}'":       true,
	} {
		assert.Equal(t, want, isArrayDefine(define), define)
	}
}

func TestColumn_CheckAttr_arrays(t *testing.T) {
	tests := []struct {
		name    string
		col     *Column
		define  string
		changed bool // ChgToArray expected
	}{
		{"jsonb with default '[]' stays jsonb",
			&Column{name: "creds", DataType: "jsonb", UdtName: "jsonb", colDefault: "'[]'::jsonb"},
			"jsonb NOT NULL DEFAULT '[]'", false},
		{"jsonb[] to jsonb",
			&Column{name: "notes", DataType: "ARRAY", UdtName: "_jsonb", colDefault: "'{}'::jsonb[]"},
			"jsonb NOT NULL DEFAULT '[]'", true},
		{"text to text[]",
			&Column{name: "tags", DataType: "text", UdtName: "text", colDefault: "''::text"},
			"text[] NOT NULL DEFAULT '{}'", true},
		{"text[] stays text[]",
			&Column{name: "tags", DataType: "ARRAY", UdtName: "_text", colDefault: "'{}'::text[]"},
			"text[] NOT NULL DEFAULT '{}'", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			flags := tt.col.CheckAttr(tt.define)
			assert.Equal(t, tt.changed, contains(flags, dbEngine.ChgToArray), "flags %v", flags)
		})
	}
}

func contains(flags []dbEngine.FlagColumn, flag dbEngine.FlagColumn) bool {
	for _, f := range flags {
		if f == flag {
			return true
		}
	}

	return false
}
