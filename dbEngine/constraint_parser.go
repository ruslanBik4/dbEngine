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

// regAddConstraint matches header of 'ALTER TABLE ... ADD CONSTRAINT name' the definition is rest of ddl
var regAddConstraint = regexp.MustCompile(
	`(?is)^\s*alter\s+table\s+(?:if\s+exists\s+)?(?:only\s+)?(?:(?:"[^"]+"|\w+)\.)?("[^"]+"|\w+)\s+add\s+constraint\s+("[^"]+"|\w+)\s+`)

var regNotValid = regexp.MustCompile(`(?i)\s+not\s+valid\s*$`)

// sqlGetConstraintDef returns definition of constraint in the same form as postgres stores it
const sqlGetConstraintDef = `SELECT pg_get_constraintdef(c.oid) as def
FROM pg_constraint c JOIN pg_class t ON t.oid = c.conrelid
WHERE t.relname = $1 AND c.conname = $2
LIMIT 1`

// ddlConstraint is parsed 'ALTER TABLE ... ADD CONSTRAINT'
type ddlConstraint struct {
	Table, Name, Define string
	NotValid            bool
}

// parseAddConstraint parses 'ALTER TABLE t ADD CONSTRAINT name <define>'
func parseAddConstraint(ddl string) (*ddlConstraint, bool) {
	head := regAddConstraint.FindStringSubmatchIndex(ddl)
	if head == nil {
		return nil, false
	}

	c := &ddlConstraint{
		Table:  unquoteIdent(ddl[head[2]:head[3]]),
		Name:   unquoteIdent(ddl[head[4]:head[5]]),
		Define: strings.TrimSpace(ddl[head[1]:]),
	}
	if loc := regNotValid.FindStringIndex(c.Define); loc != nil {
		c.NotValid = true
		c.Define = strings.TrimSpace(c.Define[:loc[0]])
	}

	return c, true
}

func unquoteIdent(name string) string {
	if strings.HasPrefix(name, `"`) {
		return strings.Trim(name, `"`)
	}

	return strings.ToLower(name)
}

// updateConstraint checks constraint in DB before running ddl:
// absent - creates, the same - skips, different - drops & adds in one statement (atomically).
// Foreign keys stay at updateIndex.
func (p *ParserCfgDDL) updateConstraint(ddl string) bool {
	c, ok := parseAddConstraint(ddl)
	if !ok || strings.HasPrefix(strings.ToLower(c.Define), "foreign") {
		return false
	}

	if c.Table != p.Name() {
		logError(fmt.Errorf(errWrongTableName.Error(), c.Table, "add constraint"), ddl, p.filename)
		return true
	}

	res, err := p.DB.Conn.SelectToMap(p.DB.ctx, sqlGetConstraintDef, c.Table, c.Name)
	if err != nil {
		logs.ErrorLog(err, "read constraint %s", c.Name)
		p.runDDL(ddl)
		return true
	}

	oldDef, exists := res["def"].(string)
	if !exists {
		p.runDDL(ddl)
		return true
	}

	// postgres rewrites definitions (IN -> = ANY(ARRAY), BETWEEN -> >= AND <=, casts),
	// so new definition is canonicalized by postgres itself on a temp copy of table
	// run directly - runDDL logs every executed statement, here only real changes are logged
	if err := p.DB.Conn.ExecDDL(p.DB.ctx, sqlReplaceConstraint(c)); err != nil {
		logError(&ErrUnknownSql{Line: p.line, Msg: err.Error(), sql: ddl}, ddl, p.filename)
		p.err = err
		return true
	}

	res, err = p.DB.Conn.SelectToMap(p.DB.ctx, sqlGetConstraintDef, c.Table, c.Name)
	if err != nil {
		logs.ErrorLog(err, "read constraint %s", c.Name)
		return true
	}

	if newDef, ok := res["def"].(string); ok && newDef != oldDef {
		logInfo(preDB_CONFIG, p.filename,
			fmt.Sprintf("constraint '%s' was changed to '%s' (old = '%s')", c.Name, newDef, oldDef),
			p.line)
	}

	return true
}

// sqlReplaceConstraint return DO-block, that recreates constraint only if its canonical define has changed
func sqlReplaceConstraint(c *ddlConstraint) string {
	tag := "$dbengine$"
	for i := 0; strings.Contains(c.Define, tag) || strings.Contains(c.Define, "$do_constraint$"); i++ {
		tag = fmt.Sprintf("$dbengine%d$", i)
	}
	notValid := ""
	if c.NotValid {
		notValid = " NOT VALID"
	}

	return fmt.Sprintf(`DO $do_constraint$
DECLARE
	tbl regclass := %[1]s::regclass;
	cname text := %[2]s;
	def text := %[3]s;
	old_def text;
	new_def text;
BEGIN
	SELECT pg_get_constraintdef(oid) INTO old_def FROM pg_constraint WHERE conrelid = tbl AND conname = cname;
	IF old_def IS NULL THEN
		EXECUTE format('ALTER TABLE %%s ADD CONSTRAINT %%I %%s%[4]s', tbl, cname, def);
		RETURN;
	END IF;

	CREATE TEMP TABLE _dbengine_constraint_chk (LIKE %[5]s);
	EXECUTE format('ALTER TABLE _dbengine_constraint_chk ADD CONSTRAINT %%I %%s%[4]s', cname, def);
	SELECT pg_get_constraintdef(oid) INTO new_def FROM pg_constraint
	WHERE conrelid = '_dbengine_constraint_chk'::regclass AND conname = cname;
	DROP TABLE _dbengine_constraint_chk;

	IF new_def IS DISTINCT FROM old_def THEN
		EXECUTE format('ALTER TABLE %%s DROP CONSTRAINT %%I, ADD CONSTRAINT %%I %%s%[4]s', tbl, cname, cname, def);
	END IF;
END
$do_constraint$`,
		tag+quoteIdentIfNeed(c.Table)+tag,
		tag+c.Name+tag,
		tag+c.Define+tag,
		notValid,
		quoteIdentIfNeed(c.Table),
	)
}

func quoteIdentIfNeed(name string) string {
	if regPlainIdent.MatchString(name) {
		return name
	}

	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

var regPlainIdent = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
