// Copyright 2020 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dbEngine

import (
	"regexp"
	"strings"
)

type FlagColumn uint8

func (f FlagColumn) String() string {
	switch f {
	case MustNotNull:
		return "MustNotNull"
	case Nullable:
		return "Nullable"
	case ChgType:
		return "ChgType"
	case ChgDefault:
		return "ChgDefault"
	case ChgLength:
		return "ChgLength"
	case ChgToArray:
		return "ChgToArray"
	default:
		return "Unknown"
	}
}

const (
	MustNotNull FlagColumn = iota
	Nullable
	ChgType
	ChgDefault
	ChgLength
	ChgToArray
)

const (
	tplAlterColumnType = " ALTER COLUMN %s TYPE %s USING %[1]s::%s"
	tplAlterNotNull    = " ALTER COLUMN %s SET not null"
	tplAlterSetDefault = " ALTER COLUMN %s SET DEFAULT %s"
)

// const for DB config messages
const (
	preDB_CONFIG  = "DB_CONFIG"
	alreadyExists = "ALREADY_EXISTS"
)

// regex const's
var (
	regColumns       = regexp.MustCompile(`\(([^():]+)`)
	regColumn        = regexp.MustCompile(`'?\b[^'():,]+\b`)
	regExprSeparator = regexp.MustCompile(`[^(\s]*\([^)]*\)|[^'():,\s]+`)
)

// regexp const for parsing DDL
var (
	regIndex            = regexp.MustCompile(`create\s+(?P<unique>unique)?\s*index(?:\s+if\s+not\s+exists)?\s+(?P<index>\w+)\s+on\s+(?P<table>\w+)(?:\s+using\s+\w+)?\s*\((?P<expr>(?:\s*(?:[^(,]*\([^)]*\)|[^'():,]+),?)+)\)\s*(?P<where>where\s+[^)]\))?`)
	regForeignIndex     = regexp.MustCompile(`alter\s+table\s+(?P<table>\w+)\s+add\s+constraint\s+(?P<index>\w+)\s+foreign\s+key\s+\((?P<expr>[^;]+?)\)\s+references\s+(?P<fTable>\w+)[\S\s]+?on\s+update\s+(?P<onUpdate>[\s\w]+?)\s+on\s+delete\s+(?P<onDelete>[\s\w]+?)\s*`)
	regCommentTable     = regexp.MustCompile(`^\s*(?i)COMMENT\s+ON\s+(?:TABLE|(?:MATERIALIZED\s)?VIEW)\s+("[^"]+"|\w+)\s+IS\s+'(.+)'`)
	regCommentColumn    = regexp.MustCompile(`^\s*(?i)COMMENT\s+ON\s+COLUMN\s+("[^"]+"|\w+)\.("[^"]+"|\w+)\s+IS\s+'(.+)'`)
	regPartitionTable   = regexp.MustCompile(`create\s+table(?:\s+if\s+not\s+exists)?\s+(\w+)\s+partition`)
	regFieldName        = regexp.MustCompile(`^"[^"]+"|\w+$`)
	RegDefault          = regexp.MustCompile(`(?i)default\s+(\(?[\w.+\s]*(?:'[^']*')?(?:\s*::\s*\w+)?\)?)`)
	regDefaultWord      = regexp.MustCompile(`(?i)\bdefault\s+`)
	regDefaultTail      = regexp.MustCompile(`(?is)^\s+(?:not\s+null|null|primary\s+key|unique|check|references|constraint|collate|generated)\b`)
	regPlainName        = regexp.MustCompile(`^[a-z_][a-z0-9_$]*$`)
	regCreateExtension  = regexp.MustCompile(`(?is)^\s*create\s+extension\s+(?:if\s+not\s+exists\s+)?("[^"]+"|\w+)(.*)$`)
	regExtVersion       = regexp.MustCompile(`(?is)\bversion\s+('[^']+'|"[^"]+"|[\w.]+)`)
	regCreateRole       = regexp.MustCompile(`(?is)^\s*create\s+(?:role|user|group)\s+(?:if\s+not\s+exists\s+)?("[^"]+"|\w+)`)
	regView             = regexp.MustCompile(`create\s+or\s+replace\s+view\s+(?P<name>\w+)\s+(with\s*\([\w,=\s]+\)\s*)?as\s+select`)
	regRelationNotExist = regexp.MustCompile(`relation\s+"(\w+)" does not exist`)
	regTypeNotExist     = regexp.MustCompile(`type\s+"(\w+)"\s+does not exist`)
)

// DB_SETTING is name of value for setting to context
const (
	DB_SETTING              = TypeCfgDB("set of CfgDB")
	RECREATE_MATERIAZE_VIEW = TypeCfgDB("drop materiaze view before create")
)

// regexp const for parsing pgError. Examples:
// Key (id)=(3) already exists. duplicate key value violates unique constraint "candidates_name_uindex"
// duplicate key value violates unique constraint "candidates_mobile_uindex"
// Key (digest(blob, 'sha1'::text))=(\x34d3fb7ceb19bf448d89ab76e7b1e16260c1d8b0) already exists.
// key (phone)=(+380) already exists.
//can't scan into dest[4]: unknown oid 16815 cannot be scanned into *[]string

var (
	regKeyWrong      = regexp.MustCompile(`[Kk]ey\s+(?:[(\w\s]+)?\((\w+)(?:,[^=]+)?\)+=\(([^)]+)\)([^.]+)`)
	RegAlreadyExists = regexp.MustCompile(`(\w+)\s+"(\w+)"(\.+"(\w+)")?\s+already\s+exists`)
	regDuplicated    = regexp.MustCompile(`duplicate key value violates unique constraint "(\w*)"`)
	regErrScanDest   = regexp.MustCompile(`can't scan into dest\[(\d+)]`)
	regErrOID        = regexp.MustCompile(`unknown oid (\d+) cannot be scanned into (\.+)`)
	regErrView       = regexp.MustCompile(`[\s\S]+?on\s+(materialized\s+)?view\s+(\w+)`)
	regErrNullValues = regexp.MustCompile(`[\s\S]+?column\s+"(\w+)"\s+of\s+relation\s+"(\w+)"\s+contains\s+null\s+values`)
)

const ErrCannotAlterColumnUsedView = "cannot alter type of a column used by a view or rule"

const (
	sqlGetExtension = `SELECT extversion FROM pg_extension WHERE extname = $1`
	sqlGetRole      = `SELECT rolname FROM pg_roles WHERE rolname = $1`
)

// DefaultOf returns the default value of a column definition ("integer DEFAULT 1 NOT NULL" → "1",
// "uuid DEFAULT gen_random_uuid() UNIQUE" → "gen_random_uuid()"), or "" when it has none.
// The value ends before the first constraint written after it.
func DefaultOf(define string) string {
	loc := regDefaultWord.FindStringIndex(define)
	if loc == nil {
		return ""
	}
	rest := define[loc[1]:]
	depth, quote := 0, byte(0)
	for i := 0; i < len(rest); i++ {
		ch := rest[i]
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '\'' || ch == '"':
			quote = ch
		case ch == '(':
			depth++
		case ch == ')':
			depth--
		case depth == 0 && ch == ',':
			return strings.TrimSpace(rest[:i])
		case depth == 0 && (ch == ' ' || ch == '\t' || ch == '\n'):
			if regDefaultTail.MatchString(rest[i:]) {
				return strings.TrimSpace(rest[:i])
			}
		}
	}

	return strings.TrimSpace(rest)
}

// QuoteName quotes a PostgreSQL name when it is not lower case or is a reserved word.
func QuoteName(name string) string {
	if strings.HasPrefix(name, `"`) || regPlainName.MatchString(name) && !pgReserved[name] {
		return name
	}

	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

var pgReserved = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`all analyse analyze and any array as asc asymmetric authorization binary both case
		cast check collate collation column concurrently constraint create cross current_catalog current_date
		current_role current_schema current_time current_timestamp current_user default deferrable desc distinct do
		else end except false fetch for foreign freeze from full grant group having ilike in initially inner
		intersect into is isnull join lateral leading left like limit localtime localtimestamp natural not notnull
		null offset on only or order outer overlaps placing primary references returning right select
		session_user similar some symmetric system_user table tablesample then to trailing true union unique user
		using variadic verbose when where window with`) {
		pgReserved[w] = true
	}
}
