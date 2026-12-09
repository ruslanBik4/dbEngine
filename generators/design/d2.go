// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package design

import (
	"fmt"
	"strings"
)

// ParseD2 reads the sql_table shapes of a D2 diagram (https://d2lang.com/tour/sql-tables):
// every child of a sql_table is a column "name: type {constraint: [primary_key; unique]}",
// and a connection between two columns (orders.user_id -> users.id) is a foreign key from
// the source column. Tables may sit inside containers. Other shapes are skipped.
func ParseD2(src string) (*Model, error) {
	toks, err := lex(src, lexOptions{hashComments: true})
	if err != nil {
		return nil, err
	}
	p := &d2Parser{parser: parser{toks: toks}, root: &d2Node{}}
	if err := p.block(p.root, nil, false); err != nil {
		return nil, err
	}

	return p.finish()
}

type d2Node struct {
	name        string
	label       string // the value after ':': the type of a column
	shape       string
	constraints []string
	children    []*d2Node
	parent      *d2Node
}

func (n *d2Node) child(name string) *d2Node {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	c := &d2Node{name: name, parent: n}
	n.children = append(n.children, c)

	return c
}

func (n *d2Node) find(name string) *d2Node {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

type d2Edge struct {
	from, to []string // full paths
	line     int
}

type d2Parser struct {
	parser
	root  *d2Node
	edges []d2Edge
}

// keywords of D2: they set a property of a shape and are not shapes themselves
var d2Keywords = map[string]bool{
	"shape": true, "label": true, "style": true, "constraint": true, "icon": true, "near": true, "width": true,
	"height": true, "tooltip": true, "link": true, "direction": true, "class": true, "classes": true, "vars": true,
	"layers": true, "scenarios": true, "steps": true, "grid-rows": true, "grid-columns": true, "grid-gap": true,
	"vertical-gap": true, "horizontal-gap": true, "top": true, "left": true, "source-arrowhead": true,
	"target-arrowhead": true,
}

// path reads a.b."c d": words separated by spaces are one name.
func (p *d2Parser) path() ([]string, error) {
	var parts []string
	var cur []string
	for {
		t := p.peek()
		switch {
		case t.kind == tIdent || t.kind == tString || t.kind == tNumber:
			p.next()
			cur = append(cur, t.text)
			continue
		case t.kind == tPunct && t.text == "-" && len(cur) > 0 && p.peekAt(1).kind == tIdent: // user-profile
			p.next()
			cur[len(cur)-1] += "-" + p.next().text
			continue
		case t.kind == tPunct && t.text == "." && len(cur) > 0:
			p.next()
			parts = append(parts, strings.Join(cur, " "))
			cur = nil
			continue
		}
		break
	}
	if len(cur) > 0 {
		parts = append(parts, strings.Join(cur, " "))
	}
	if len(parts) == 0 {
		return nil, p.errorf("expected a name, found %q", p.peek().text)
	}

	return parts, nil
}

// arrow reads ->, <-, <-> or -- and reports the direction: 1 forward, -1 backward, 0 none.
func (p *d2Parser) arrow() (int, bool) {
	switch {
	case p.accept("->"):
		return 1, true
	case p.is("<-"):
		p.next()
		if p.accept(">") {
			return 0, true
		}
		return -1, true
	case p.is("-") && p.peekAt(1).text == "-":
		p.next()
		p.next()
		return 0, true
	}
	return 0, false
}

// value reads the text after ':' up to '{', a newline or '}'.
func (p *d2Parser) value() []token {
	var toks []token
	for {
		t := p.peek()
		if t.kind == tNewline || t.kind == tEOF || t.kind == tPunct && (t.text == "{" || t.text == "}") {
			return toks
		}
		toks = append(toks, p.next())
	}
}

func (p *d2Parser) block(node *d2Node, prefix []string, nested bool) error {
	for {
		p.skipNewlines()
		t := p.peek()
		switch {
		case t.kind == tEOF:
			if nested {
				return p.errorf("unclosed {")
			}
			return nil
		case t.kind == tPunct && t.text == "}":
			if !nested {
				return p.errorf("unexpected }")
			}
			p.next()
			return nil
		case t.kind == tPunct && (t.text == "*" || t.text == "(" || t.text == "..." || t.text == "@" || t.text == "&" || t.text == "!"):
			p.skipStatement() // globs, imports, filters
			continue
		}
		path, err := p.path()
		if err != nil {
			return err
		}
		if dir, ok := p.arrow(); ok {
			chain := [][]string{path}
			dirs := []int{dir}
			for {
				next, err := p.path()
				if err != nil {
					return err
				}
				chain = append(chain, next)
				d, ok := p.arrow()
				if !ok {
					break
				}
				dirs = append(dirs, d)
			}
			for i, d := range dirs {
				from, to := full(prefix, chain[i]), full(prefix, chain[i+1])
				if d < 0 {
					from, to = to, from
				}
				p.edges = append(p.edges, d2Edge{from: from, to: to, line: t.line})
			}
			p.skipStatement()
			continue
		}

		last := strings.ToLower(path[len(path)-1])
		if d2Keywords[last] {
			owner := node
			for _, name := range path[:len(path)-1] {
				owner = owner.child(name)
			}
			var val []token
			if p.accept(":") {
				if p.is("[") {
					val = p.list()
				} else {
					val = p.value()
				}
			}
			switch last {
			case "shape":
				if len(val) > 0 {
					owner.shape = strings.ToLower(val[0].text)
				}
			case "constraint":
				for _, v := range val {
					if v.kind == tIdent || v.kind == tString {
						owner.constraints = append(owner.constraints, strings.ToLower(v.text))
					}
				}
			}
			if p.accept("{") {
				if err := p.skipBlock(); err != nil {
					return err
				}
			}
			continue
		}

		target := node
		for _, name := range path {
			target = target.child(name)
		}
		if p.accept(":") {
			if val := p.value(); len(val) > 0 {
				target.label = joinType(val)
			}
		}
		if p.accept("{") {
			if err := p.block(target, full(prefix, path), true); err != nil {
				return err
			}
		}
	}
}

// list reads [a; b; c].
func (p *d2Parser) list() []token {
	p.next()
	var toks []token
	for !p.accept("]") {
		t := p.next()
		if t.kind == tEOF {
			break
		}
		if t.kind != tNewline && t.text != "," {
			toks = append(toks, t)
		}
	}
	return toks
}

// skipStatement skips the rest of a statement with its block.
func (p *d2Parser) skipStatement() {
	for {
		t := p.peek()
		switch {
		case t.kind == tNewline || t.kind == tEOF || t.kind == tPunct && t.text == "}":
			return
		case t.kind == tPunct && t.text == "{":
			p.next()
			_ = p.skipBlock()
			return
		}
		p.next()
	}
}

func full(prefix, path []string) []string {
	return append(append([]string{}, prefix...), path...)
}

// joinType joins the tokens of a type: varchar(255), timestamp with time zone, decimal(10, 2).
func joinType(toks []token) string {
	var b strings.Builder
	for i, t := range toks {
		if i > 0 && t.kind == tIdent && toks[i-1].kind == tIdent {
			b.WriteString(" ")
		}
		b.WriteString(t.text)
	}
	return b.String()
}

func (p *d2Parser) finish() (*Model, error) {
	m := &Model{}
	tables := map[*d2Node]*Table{}
	var walk func(n *d2Node)
	walk = func(n *d2Node) {
		for _, c := range n.children {
			if c.shape != "sql_table" {
				walk(c)
				continue
			}
			t := &Table{Name: c.name}
			for _, col := range c.children {
				column := &Column{Name: col.name, Type: col.label}
				if column.Type == "" {
					column.Type = "text"
				}
				for _, k := range col.constraints {
					switch k {
					case "primary_key", "pk", "primary key":
						column.PK, column.NotNull = true, true
					case "unique", "unq", "uk":
						column.Unique = true
					case "not_null", "not null":
						column.NotNull = true
					}
				}
				t.Columns = append(t.Columns, column)
			}
			m.serialID(t)
			tables[c] = t
			m.Tables = append(m.Tables, t)
		}
	}
	walk(p.root)
	if len(m.Tables) == 0 {
		return nil, fmt.Errorf("the diagram has no sql_table shapes")
	}

	for _, e := range p.edges {
		ft, fc := p.column(e.from, tables)
		tt, tc := p.column(e.to, tables)
		if ft == nil || tt == nil {
			continue // a connection between other shapes
		}
		if fc == nil || tc == nil {
			return nil, fmt.Errorf("line %d: connect columns, not tables: %s -> %s",
				e.line, strings.Join(e.from, "."), strings.Join(e.to, "."))
		}
		m.Refs = append(m.Refs, &Ref{Table: ft.Name, Columns: []string{fc.Name}, RefTable: tt.Name, RefColumns: []string{tc.Name}})
	}

	return m, nil
}

// column resolves a path to a table and, when the path goes on to a column, the column.
func (p *d2Parser) column(path []string, tables map[*d2Node]*Table) (*Table, *Column) {
	n := p.root
	for i, name := range path {
		n = n.find(name)
		if n == nil {
			return nil, nil
		}
		if t, ok := tables[n]; ok {
			if i == len(path)-1 {
				return t, nil
			}
			if i == len(path)-2 {
				return t, t.Column(path[i+1])
			}
			return nil, nil
		}
	}
	return nil, nil
}
