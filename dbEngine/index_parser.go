// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dbEngine

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/ruslanBik4/logs"
)

// regCreateIndexHead matches header of 'CREATE [UNIQUE] INDEX ... ON table', rest of ddl is definition (USING, columns, INCLUDE, WHERE ...)
var regCreateIndexHead = regexp.MustCompile(
	`(?is)^\s*create\s+(unique\s+)?index\s+(concurrently\s+)?(?:if\s+not\s+exists\s+)?("[^"]+"|\w+)\s+on\s+(only\s+)?(?:(?:"[^"]+"|\w+)\.)?("[^"]+"|\w+)`)

const sqlGetIndexDef = `SELECT pg_get_indexdef(i.indexrelid) as def, t.relname as tbl
FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid JOIN pg_class t ON t.oid = i.indrelid
WHERE c.relname = $1 AND pg_table_is_visible(c.oid)
LIMIT 1`

// ddlIndex is parsed 'CREATE INDEX'
type ddlIndex struct {
	Name, Table string
	// Rest is everything after table name
	Rest   string
	Unique bool
	Only   bool
}

// parseCreateIndex parses 'CREATE [UNIQUE] INDEX [CONCURRENTLY] [IF NOT EXISTS] name ON [ONLY] table ...'
func parseCreateIndex(ddl string) (*ddlIndex, bool) {
	m := regCreateIndexHead.FindStringSubmatchIndex(ddl)
	if m == nil {
		return nil, false
	}

	return &ddlIndex{
		Unique: m[2] > -1,
		Name:   unquoteIdent(ddl[m[6]:m[7]]),
		Only:   m[8] > -1,
		Table:  unquoteIdent(ddl[m[10]:m[11]]),
		Rest:   strings.TrimSpace(ddl[m[1]:]),
	}, true
}

// sql returns 'CREATE INDEX' for table (without CONCURRENTLY - it isn't allowed in DO-block)
func (ind *ddlIndex) sql(name, table string) string {
	b := &strings.Builder{}
	b.WriteString("CREATE ")
	if ind.Unique {
		b.WriteString("UNIQUE ")
	}
	b.WriteString("INDEX " + name + " ON ")
	if ind.Only {
		b.WriteString("ONLY ")
	}
	b.WriteString(table + " " + ind.Rest)

	return b.String()
}

// updateIndexDef checks index in DB before running ddl:
// absent - creates, belongs to other table - error, the same - skips, different - recreates in one transaction.
// Postgres canonicalizes the new definition on a temp copy of table, so expressions, USING, INCLUDE, WHERE,
// NULLS NOT DISTINCT etc. are compared exactly.
func (p *ParserCfgDDL) updateIndexDef(ddl string) bool {
	ind, ok := parseCreateIndex(ddl)
	if !ok {
		return false
	}

	if ind.Table != p.Name() {
		logError(fmt.Errorf(errWrongTableName.Error(), ind.Table, "create index"), ddl, p.filename)
		return true
	}

	oldDef, oldTable, err := p.readIndexDef(ind.Name)
	switch {
	case err != nil:
		logs.ErrorLog(err, "read index %s", ind.Name)
		p.runDDL(ddl)
		return true

	case oldDef == "":
		p.runDDL(ddl)
		return true

	case oldTable != ind.Table:
		logError(&ErrUnknownSql{
			Line: p.line,
			Msg:  fmt.Sprintf("index name '%s' is already used by table '%s', choose other name for index on '%s'. ", ind.Name, oldTable, ind.Table),
			sql:  ddl,
		}, ddl, p.filename)
		return true
	}

	if err := p.DB.Conn.ExecDDL(p.DB.ctx, sqlReplaceIndex(ind)); err != nil {
		logError(&ErrUnknownSql{Line: p.line, Msg: err.Error(), sql: ddl}, ddl, p.filename)
		p.err = err
		return true
	}

	if newDef, _, err := p.readIndexDef(ind.Name); err != nil {
		logs.ErrorLog(err, "read index %s", ind.Name)
	} else if newDef != oldDef {
		logInfo(preDB_CONFIG, p.filename,
			fmt.Sprintf("index '%s' was changed to '%s' (old = '%s')", ind.Name, newDef, oldDef),
			p.line)
	}

	return true
}

func (p *ParserCfgDDL) readIndexDef(name string) (def, table string, err error) {
	res, err := p.DB.Conn.SelectToMap(p.DB.ctx, sqlGetIndexDef, name)
	if err != nil {
		return "", "", err
	}

	def, _ = res["def"].(string)
	table, _ = res["tbl"].(string)

	return def, table, nil
}

// sqlReplaceIndex returns DO-block, that recreates index only if its canonical define has changed
func sqlReplaceIndex(ind *ddlIndex) string {
	tag := dollarTag(ind.Rest, "$dbengine$")
	lit := func(s string) string { return tag + s + tag }
	table := quoteIdentIfNeed(ind.Table)

	return fmt.Sprintf(`DO $do_index$
DECLARE
	iname text := %[1]s;
	ddl text := %[2]s;
	old_idx regclass;
	old_def text;
	new_def text;
BEGIN
	SELECT i.indexrelid::regclass, pg_get_indexdef(i.indexrelid) INTO old_idx, old_def
	FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
	WHERE c.relname = iname AND pg_table_is_visible(c.oid);
	IF old_def IS NULL THEN
		EXECUTE ddl;
		RETURN;
	END IF;

	CREATE TEMP TABLE _dbengine_index_chk (LIKE %[3]s);
	EXECUTE %[4]s;
	SELECT pg_get_indexdef('_dbengine_index_chk_idx'::regclass) INTO new_def;
	DROP TABLE _dbengine_index_chk;

	-- compare definition after table name: 'CREATE [UNIQUE] INDEX name ON table USING ...'
	IF (old_def LIKE 'CREATE UNIQUE %%') IS DISTINCT FROM (new_def LIKE 'CREATE UNIQUE %%') OR
	   substr(old_def, strpos(old_def, ' USING ')) IS DISTINCT FROM substr(new_def, strpos(new_def, ' USING ')) THEN
		EXECUTE format('DROP INDEX %%s', old_idx);
		EXECUTE ddl;
	END IF;
END
$do_index$`,
		lit(ind.Name),
		lit(ind.sql(quoteIdentIfNeed(ind.Name), table)),
		table,
		lit(ind.sql("_dbengine_index_chk_idx", "_dbengine_index_chk")),
	)
}

// dollarTag returns tag for dollar-quoting which isn't contained in s
func dollarTag(s, tag string) string {
	base := strings.TrimSuffix(tag, "$")
	for i := 0; strings.Contains(s, tag); i++ {
		tag = fmt.Sprintf("%s%d$", base, i)
	}

	return tag
}
