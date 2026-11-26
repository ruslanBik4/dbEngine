// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dbEngine

import (
	"regexp"
	"strings"
)

// regCreateTableHead matches only the header of CREATE TABLE statement - up to the opening bracket.
// The body is parsed by scanner (splitTopLevel), because regexp can't handle nested brackets,
// quoted strings, comments and table constraints reliably.
var regCreateTableHead = regexp.MustCompile(
	`(?is)^\s*create\s+(?:(?:global|local)\s+)?(?:(?:temp|temporary|unlogged)\s+)?table\s+(?:if\s+not\s+exists\s+)?(?:(?:"[^"]+"|\w+)\.)?("[^"]+"|\w+)\s*\(`)

// tableConstraintKeywords - first word of table-level element that is not a column
var tableConstraintKeywords = map[string]struct{}{
	"constraint": {},
	"primary":    {},
	"unique":     {},
	"check":      {},
	"foreign":    {},
	"exclude":    {},
	"like":       {},
}

// ddlTableDef is result of parsing CREATE TABLE statement
type ddlTableDef struct {
	Name        string
	Columns     []ddlColumnDef
	Constraints []string
	// Tail is text after closing bracket (PARTITION BY, INHERITS, WITH ... )
	Tail string
}

// ddlColumnDef is a column definition from CREATE TABLE
type ddlColumnDef struct {
	// Name as written in DDL (may be quoted)
	Name string
	// Define is everything after name: type, default, not null etc.
	Define string
	// Full is whole definition "name define"
	Full string
}

// parseCreateTable parses CREATE TABLE statement, returns false if ddl isn't a CREATE TABLE
func parseCreateTable(ddl string) (*ddlTableDef, bool) {
	head := regCreateTableHead.FindStringSubmatchIndex(ddl)
	if head == nil {
		return nil, false
	}

	// schema prefix isn't captured
	name := ddl[head[2]:head[3]]
	if strings.HasPrefix(name, `"`) {
		name = strings.Trim(name, `"`)
	} else {
		name = strings.ToLower(name)
	}

	// head[1] points right after '('
	body, end, ok := scanBracketBody(ddl, head[1])
	if !ok {
		return nil, false
	}

	def := &ddlTableDef{Name: name, Tail: strings.TrimSpace(ddl[end:])}
	for _, item := range splitTopLevel(body, ',') {
		item = strings.TrimSpace(stripSQLComments(item))
		if item == "" {
			continue
		}
		colName, define := splitColumnName(item)
		if _, isConstraint := tableConstraintKeywords[strings.ToLower(colName)]; isConstraint && !strings.HasPrefix(colName, `"`) {
			def.Constraints = append(def.Constraints, item)
			continue
		}
		def.Columns = append(def.Columns, ddlColumnDef{Name: colName, Define: define, Full: item})
	}

	return def, true
}

// scanBracketBody scans s from start (position right after opening bracket)
// and returns content up to matching closing bracket and position after it.
// It skips brackets inside 'strings', "identifiers", $$dollar quoted$$ strings and comments.
func scanBracketBody(s string, start int) (string, int, bool) {
	depth := 1
	for i := start; i < len(s); i++ {
		switch c := s[i]; c {
		case '\'', '"':
			i = skipQuoted(s, i, c)
		case '$':
			i = skipDollarQuoted(s, i)
		case '-':
			if i+1 < len(s) && s[i+1] == '-' {
				i = skipLineComment(s, i)
			}
		case '/':
			if i+1 < len(s) && s[i+1] == '*' {
				i = skipBlockComment(s, i)
			}
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[start:i], i + 1, true
			}
		}
	}

	return "", 0, false
}

// splitTopLevel splits s by sep, ignoring separators inside brackets, quotes and comments
func splitTopLevel(s string, sep byte) []string {
	res := make([]string, 0)
	depth, last := 0, 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '\'', '"':
			i = skipQuoted(s, i, c)
		case '$':
			i = skipDollarQuoted(s, i)
		case '-':
			if i+1 < len(s) && s[i+1] == '-' {
				i = skipLineComment(s, i)
			}
		case '/':
			if i+1 < len(s) && s[i+1] == '*' {
				i = skipBlockComment(s, i)
			}
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case sep:
			if depth == 0 {
				res = append(res, s[last:i])
				last = i + 1
			}
		}
	}

	return append(res, s[last:])
}

// splitStatements splits ddl script by ';' which are out of 'strings', "identifiers",
// $$dollar quoted$$ bodies and comments
func splitStatements(s string) []string {
	res := make([]string, 0)
	last := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '\'', '"':
			i = skipQuoted(s, i, c)
		case '$':
			i = skipDollarQuoted(s, i)
		case '-':
			if i+1 < len(s) && s[i+1] == '-' {
				i = skipLineComment(s, i)
			}
		case '/':
			if i+1 < len(s) && s[i+1] == '*' {
				i = skipBlockComment(s, i)
			}
		case ';':
			res = append(res, s[last:i])
			last = i + 1
		}
	}

	return append(res, s[last:])
}

// trimLeadingComments removes spaces, -- and /* */ comments at the beginning of statement,
// returns rest of statement & count of removed lines
func trimLeadingComments(s string) (string, int) {
	i := 0
	for i < len(s) {
		switch {
		case isSpace(rune(s[i])):
			i++
		case strings.HasPrefix(s[i:], "--"):
			i = skipLineComment(s, i)
		case strings.HasPrefix(s[i:], "/*"):
			i = skipBlockComment(s, i) + 1
		default:
			return s[i:], strings.Count(s[:i], "\n")
		}
	}

	return "", strings.Count(s, "\n")
}

// stripSQLComments removes -- and /* */ comments outside quotes
func stripSQLComments(s string) string {
	if !strings.Contains(s, "--") && !strings.Contains(s, "/*") {
		return s
	}

	b := &strings.Builder{}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\'' || c == '"':
			j := skipQuoted(s, i, c)
			b.WriteString(s[i:min(j+1, len(s))])
			i = j
		case c == '-' && i+1 < len(s) && s[i+1] == '-':
			i = skipLineComment(s, i)
			b.WriteByte('\n')
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			i = skipBlockComment(s, i)
			b.WriteByte(' ')
		default:
			b.WriteByte(c)
		}
	}

	return b.String()
}

// splitColumnName returns first identifier (quoted or plain) and rest of definition
func splitColumnName(item string) (string, string) {
	if strings.HasPrefix(item, `"`) {
		end := skipQuoted(item, 0, '"')
		if end >= len(item) {
			return item, ""
		}
		return item[:end+1], strings.TrimSpace(item[end+1:])
	}

	if i := strings.IndexFunc(item, isSpace); i > 0 {
		return item[:i], strings.TrimSpace(item[i:])
	}

	return item, ""
}

func isSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r'
}

// skipQuoted returns position of closing quote (doubled quote is escaped)
func skipQuoted(s string, i int, q byte) int {
	for j := i + 1; j < len(s); j++ {
		if s[j] == q {
			if j+1 < len(s) && s[j+1] == q {
				j++
				continue
			}
			return j
		}
	}
	return len(s)
}

// skipDollarQuoted skips $tag$...$tag$ string, returns position of last '$' or i if it isn't dollar-quote
func skipDollarQuoted(s string, i int) int {
	end := strings.IndexByte(s[i+1:], '$')
	if end < 0 {
		return i
	}
	tag := s[i : i+end+2]
	for _, r := range tag[1 : len(tag)-1] {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return i
		}
	}
	if close := strings.Index(s[i+len(tag):], tag); close >= 0 {
		return i + len(tag) + close + len(tag) - 1
	}
	return len(s)
}

func skipLineComment(s string, i int) int {
	if end := strings.IndexByte(s[i:], '\n'); end >= 0 {
		return i + end
	}
	return len(s)
}

func skipBlockComment(s string, i int) int {
	if end := strings.Index(s[i+2:], "*/"); end >= 0 {
		return i + 2 + end + 1
	}
	return len(s)
}

var regNotNull = regexp.MustCompile(`(?i)\s+not\s+null\b`)
