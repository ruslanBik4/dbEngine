// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package design

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// ParseMermaid reads a Mermaid erDiagram (https://mermaid.js.org/syntax/entityRelationshipDiagram.html),
// also inside a Markdown ```mermaid block.
//
// Mermaid draws relationships between entities, not between columns, so the
// foreign keys are found by these rules:
//   - the entity on the "many" side of a relationship (o{, |{, }o, }|) holds the key;
//     in a one-to-one relationship it is the entity with a matching column, else the right one;
//   - the key column is <parent>_<pk>, <parent><Pk>, <parent>_id, or the only unused FK column;
//     when there is none, <parent>_<pk> is added, NOT NULL unless the parent side is optional (|o, o|);
//   - an entity without attributes gets "id int PK", and a single int PK named id is auto-increment;
//   - a many-to-many relationship becomes a junction table.
//
// Table names are snake_case (CUSTOMER → customer, LINE-ITEM → line_item); column names stay as written.
func ParseMermaid(src string) (*Model, error) {
	if i := strings.Index(src, "```mermaid"); i >= 0 {
		src = src[i+len("```mermaid"):]
		if j := strings.Index(src, "```"); j >= 0 {
			src = src[:j]
		}
	}
	p := &mermaidParser{m: &Model{}, byID: map[string]*mermaidEntity{}}
	if err := p.parse(src); err != nil {
		return nil, err
	}

	return p.m, p.finish()
}

type mermaidEntity struct {
	table *Table
	fk    map[string]bool // columns marked FK
	used  map[string]bool // FK columns given to a relationship
}

type mermaidRel struct {
	left, right  string
	lCard, rCard string
	label        string
	line         int
}

type mermaidParser struct {
	m     *Model
	byID  map[string]*mermaidEntity
	order []*mermaidEntity
	rels  []mermaidRel
}

var (
	regMermaidName   = `("[^"]+"|[\p{L}\p{N}_*-]+)`
	regMermaidEntity = regexp.MustCompile(`^` + regMermaidName + `(?:\s*\[\s*("[^"]*"|[^\]]*)\s*\])?\s*(\{.*)?$`)
	regMermaidRel    = regexp.MustCompile(`^` + regMermaidName + `\s*([|}][|o]|[|}]o|o[|}])\s*(--|\.\.)\s*([|o][|{]|o[|{])\s*` +
		regMermaidName + `\s*(?::\s*(.*))?$`)
	regMermaidAttr = regexp.MustCompile(`^([^\s"]+)\s+(\*?[^\s",]+)((?:\s+(?:PK|FK|UK)(?:\s*,\s*(?:PK|FK|UK))*)?)\s*(?:"([^"]*)")?\s*$`)
	regParenSpaces = regexp.MustCompile(`\(\s*([^)]*?)\s*\)`)
)

func unquote(s string) string { return strings.Trim(s, `"`) }

func (p *mermaidParser) entity(id string) *mermaidEntity {
	id = unquote(id)
	if e, ok := p.byID[id]; ok {
		return e
	}
	e := &mermaidEntity{table: &Table{Name: schema.Snake(strings.ReplaceAll(id, "-", "_"))},
		fk: map[string]bool{}, used: map[string]bool{}}
	p.byID[id] = e
	p.order = append(p.order, e)

	return e
}

func (p *mermaidParser) parse(src string) error {
	lines := strings.Split(src, "\n")
	started := false
	var current *mermaidEntity
	for n := 0; n < len(lines); n++ {
		line := strings.TrimSpace(lines[n])
		if i := strings.Index(line, "%%"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line == "" {
			continue
		}
		if !started {
			if line == "erDiagram" || strings.HasPrefix(line, "erDiagram ") {
				started = true
				continue
			}
			if strings.HasPrefix(line, "---") || strings.Contains(line, ":") { // front matter
				continue
			}
			return fmt.Errorf("line %d: a Mermaid ER diagram starts with erDiagram", n+1)
		}
		if current != nil {
			body, closed := strings.CutSuffix(line, "}")
			body = strings.TrimSpace(body)
			if body != "" {
				if err := p.attribute(current, body, n+1); err != nil {
					return err
				}
			}
			if closed {
				current = nil
			}
			continue
		}
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "direction ") || strings.HasPrefix(low, "title ") ||
			strings.HasPrefix(low, "acctitle") || strings.HasPrefix(low, "accdescr") ||
			strings.HasPrefix(low, "style ") || strings.HasPrefix(low, "classdef ") || strings.HasPrefix(low, "class ") {
			continue
		}
		if m := regMermaidRel.FindStringSubmatch(line); m != nil {
			p.entity(m[1])
			p.entity(m[5])
			p.rels = append(p.rels, mermaidRel{left: unquote(m[1]), lCard: m[2], rCard: m[4],
				right: unquote(m[5]), label: unquote(strings.TrimSpace(m[6])), line: n + 1})
			continue
		}
		if m := regMermaidEntity.FindStringSubmatch(line); m != nil {
			e := p.entity(m[1])
			if label := unquote(strings.TrimSpace(m[2])); label != "" {
				e.table.Name = schema.Snake(strings.ReplaceAll(label, "-", "_"))
			}
			if body := strings.TrimSpace(m[3]); body != "" {
				body = strings.TrimSpace(strings.TrimPrefix(body, "{"))
				inner, closed := strings.CutSuffix(body, "}")
				if inner = strings.TrimSpace(inner); inner != "" {
					if err := p.attribute(e, inner, n+1); err != nil {
						return err
					}
				}
				if !closed {
					current = e
				}
			}
			continue
		}
		return fmt.Errorf("line %d: cannot read %q", n+1, line)
	}
	if current != nil {
		return fmt.Errorf("entity %s: unclosed {", current.table.Name)
	}
	if !started {
		return fmt.Errorf("no erDiagram found")
	}

	return nil
}

func (p *mermaidParser) attribute(e *mermaidEntity, line string, n int) error {
	line = regParenSpaces.ReplaceAllStringFunc(line, func(s string) string { return strings.ReplaceAll(s, " ", "") })
	m := regMermaidAttr.FindStringSubmatch(line)
	if m == nil {
		return fmt.Errorf("line %d: cannot read attribute %q: write it as: type name PK,FK \"comment\"", n, line)
	}
	name, star := strings.CutPrefix(m[2], "*")
	c := &Column{Name: name, Type: m[1], Note: m[4], PK: star}
	for _, key := range strings.FieldsFunc(m[3], func(r rune) bool { return r == ',' || r == ' ' }) {
		switch key {
		case "PK":
			c.PK = true
		case "UK":
			c.Unique = true
		case "FK":
			e.fk[strings.ToLower(name)] = true
		}
	}
	e.table.Columns = append(e.table.Columns, c)

	return nil
}

// singular makes a simple English singular: orders → order, categories → category, boxes → box.
func singular(name string) string {
	low := strings.ToLower(name)
	switch {
	case strings.HasSuffix(low, "ies") && len(name) > 3:
		return name[:len(name)-3] + "y"
	case strings.HasSuffix(low, "sses"), strings.HasSuffix(low, "xes"), strings.HasSuffix(low, "ches"), strings.HasSuffix(low, "shes"):
		return name[:len(name)-2]
	case strings.HasSuffix(low, "s") && !strings.HasSuffix(low, "ss") && len(name) > 1:
		return name[:len(name)-1]
	}
	return name
}

func many(card string) bool     { return strings.ContainsAny(card, "{}") }
func optional(card string) bool { return strings.Contains(card, "o") }

func (p *mermaidParser) finish() error {
	for _, e := range p.order {
		t := e.table
		if len(t.Columns) == 0 {
			t.Columns = []*Column{{Name: "id", Type: "int", PK: true}}
		}
		pk := t.PrimaryKey()
		if len(pk) == 0 {
			if c := t.Column("id"); c != nil {
				c.PK, pk = true, []string{c.Name}
			}
		}
		p.m.serialID(t)
		for _, c := range t.Columns {
			c.NotNull = c.NotNull || c.PK
		}
		p.m.Tables = append(p.m.Tables, t)
	}

	for _, r := range p.rels {
		parent, child := p.byID[r.left], p.byID[r.right]
		parentCard := r.lCard
		switch {
		case many(r.lCard) && many(r.rCard):
			if err := p.m.junction("", parent.table, nil, child.table, nil); err != nil {
				return fmt.Errorf("line %d: %w", r.line, err)
			}
			continue
		case many(r.lCard):
			parent, child, parentCard = child, parent, r.rCard
		case !many(r.rCard) && p.keyColumn(parent, child.table, false) != nil && p.keyColumn(child, parent.table, false) == nil:
			parent, child, parentCard = child, parent, r.rCard // one-to-one: the left entity has the key
		}
		if err := p.reference(child, parent, !optional(parentCard), !many(r.lCard) && !many(r.rCard)); err != nil {
			return fmt.Errorf("line %d: %w", r.line, err)
		}
	}

	return nil
}

// keyColumn finds the column of child that references parent, or nil.
func (p *mermaidParser) keyColumn(child *mermaidEntity, parent *Table, anyFK bool) *Column {
	pk := parent.PrimaryKey()
	pkName := "id"
	if len(pk) == 1 {
		pkName = pk[0]
	}
	norm := func(s string) string { return strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(s)) }
	var wanted []string
	for _, name := range []string{parent.Name, singular(parent.Name)} {
		wanted = append(wanted, norm(name+pkName), norm(name+"id"))
	}
	for _, c := range child.table.Columns {
		if child.used[strings.ToLower(c.Name)] || c.PK && len(child.table.PrimaryKey()) == 1 {
			continue
		}
		for _, w := range wanted {
			if norm(c.Name) == w {
				return c
			}
		}
	}
	if !anyFK {
		return nil
	}
	var free []*Column
	for _, c := range child.table.Columns {
		name := strings.ToLower(c.Name)
		if child.fk[name] && !child.used[name] {
			if strings.Contains(norm(c.Name), norm(singular(parent.Name))) {
				return c
			}
			free = append(free, c)
		}
	}
	if len(free) == 1 {
		return free[0]
	}

	return nil
}

// reference adds the foreign key from child to parent.
func (p *mermaidParser) reference(child, parent *mermaidEntity, required, oneToOne bool) error {
	pk := parent.table.PrimaryKey()
	if len(pk) != 1 {
		return fmt.Errorf("%s has %d primary key columns: Mermaid cannot say which columns reference it",
			parent.table.Name, len(pk))
	}
	key := parent.table.Column(pk[0])
	c := p.keyColumn(child, parent.table, true)
	if c == nil {
		c = &Column{Name: schema.Snake(singular(parent.table.Name)) + "_" + key.Name, Type: plainType(p.m, key.Type), NotNull: required}
		child.table.Columns = append(child.table.Columns, c)
	}
	child.used[strings.ToLower(c.Name)] = true
	if oneToOne && !c.PK {
		c.Unique = true
	}
	action := ""
	if required && !c.PK {
		c.NotNull = true
	} else if !c.NotNull && !c.PK {
		action = "set null"
	}
	p.m.Refs = append(p.m.Refs, &Ref{Table: child.table.Name, Columns: []string{c.Name},
		RefTable: parent.table.Name, RefColumns: []string{key.Name}, OnDelete: action})

	return nil
}
