// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package design

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// ParseDBML reads DBML, the language of dbdiagram.io and dbdocs.io
// (https://dbml.dbdiagram.io/docs): Project, Table (with settings, notes and
// indexes), TablePartial, Enum and Ref. TableGroup, Note and Records are skipped.
// A many-to-many reference (<>) becomes a junction table, as dbdiagram exports it.
func ParseDBML(src string) (*Model, error) {
	toks, err := lex(src, lexOptions{})
	if err != nil {
		return nil, err
	}
	p := &dbmlParser{parser: parser{toks: toks}, m: &Model{}, aliases: map[string]string{},
		partials: map[string]*Table{}}
	if err := p.parse(); err != nil {
		return nil, err
	}

	return p.m, nil
}

type dbmlParser struct {
	parser
	m        *Model
	aliases  map[string]string
	partials map[string]*Table
	refs     []dbmlRef
}

// setting is one item of [settings].
type setting struct {
	key string  // lower case, words joined by one space: "primary key"
	val []token // the tokens after ':'
}

type endpoint struct {
	table string
	cols  []string
}

type dbmlRef struct {
	name     string
	from, to endpoint
	op       string
	settings []setting
	line     int
}

func (p *dbmlParser) parse() error {
	for {
		p.skipNewlines()
		t := p.peek()
		if t.kind == tEOF {
			break
		}
		if t.kind != tIdent {
			return p.errorf("unexpected %q", t.text)
		}
		var err error
		switch strings.ToLower(t.text) {
		case "project":
			err = p.project()
		case "table":
			p.next()
			_, err = p.table(false)
		case "tablepartial":
			p.next()
			_, err = p.table(true)
		case "enum":
			err = p.enum()
		case "ref":
			err = p.ref()
		default: // TableGroup, Note, Records, DiagramView ...
			for !p.is("{") && p.peek().kind != tEOF {
				p.next()
			}
			if err = p.expect("{"); err == nil {
				err = p.skipBlock()
			}
		}
		if err != nil {
			return err
		}
	}

	return p.finish()
}

func (p *dbmlParser) project() error {
	p.next()
	for !p.is("{") && p.peek().kind != tEOF {
		p.next()
	}
	if err := p.expect("{"); err != nil {
		return err
	}
	for {
		p.skipNewlines()
		if p.accept("}") {
			return nil
		}
		key, err := p.name()
		if err != nil {
			return err
		}
		switch {
		case p.accept(":"):
			val := p.next()
			switch strings.ToLower(key) {
			case "database_type":
				p.m.Database = val.text
			case "note":
				p.m.Note = val.text
			}
			p.skipToEnd()
		case p.accept("{"):
			if strings.EqualFold(key, "note") {
				p.skipNewlines()
				p.m.Note = p.next().text
				p.skipNewlines()
				if err := p.expect("}"); err != nil {
					return err
				}
			} else if err := p.skipBlock(); err != nil {
				return err
			}
		default:
			p.skipToEnd()
		}
	}
}

func (p *dbmlParser) table(partial bool) (*Table, error) {
	name, err := p.qualified()
	if err != nil {
		return nil, err
	}
	t := &Table{Name: name}
	if p.accept("as") {
		alias, err := p.name()
		if err != nil {
			return nil, err
		}
		p.aliases[strings.ToLower(alias)] = name
	}
	if p.is("[") {
		settings, err := p.settings()
		if err != nil {
			return nil, err
		}
		for _, s := range settings {
			if s.key == "note" && len(s.val) > 0 {
				t.Note = s.val[0].text
			}
		}
	}
	if err := p.expect("{"); err != nil {
		return nil, err
	}
	for {
		p.skipNewlines()
		if p.accept("}") {
			break
		}
		switch {
		case p.is("~"):
			p.next()
			name, err := p.name()
			if err != nil {
				return nil, err
			}
			part := p.partials[strings.ToLower(name)]
			if part == nil {
				return nil, p.errorf("unknown table partial %s", name)
			}
			p.inject(t, part)
		case p.is("note") && (p.peekAt(1).text == ":" || p.peekAt(1).text == "{"):
			p.next()
			if p.accept("{") {
				p.skipNewlines()
				t.Note = p.next().text
				p.skipNewlines()
				if err := p.expect("}"); err != nil {
					return nil, err
				}
			} else {
				p.next()
				t.Note = p.next().text
			}
		case p.is("indexes") && p.peekAt(1).text == "{":
			p.next()
			p.next()
			if err := p.indexes(t); err != nil {
				return nil, err
			}
		case p.peek().kind == tIdent && p.peekAt(1).text == "{" && !p.peek().quoted: // checks { } ...
			p.next()
			p.next()
			if err := p.skipBlock(); err != nil {
				return nil, err
			}
		default:
			if err := p.column(t); err != nil {
				return nil, err
			}
		}
	}
	if partial {
		p.partials[strings.ToLower(name)] = t
	} else {
		p.m.Tables = append(p.m.Tables, t)
	}

	return t, nil
}

// inject adds the columns, indexes and note of a partial; the table's own columns win.
func (p *dbmlParser) inject(t, part *Table) {
	for _, c := range part.Columns {
		if t.Column(c.Name) == nil {
			copied := *c
			t.Columns = append(t.Columns, &copied)
		}
	}
	t.Indexes = append(t.Indexes, part.Indexes...)
	if t.Note == "" {
		t.Note = part.Note
	}
	for _, r := range p.refs {
		if strings.EqualFold(r.from.table, part.Name) {
			r.from.table = t.Name
			p.refs = append(p.refs, r)
		}
	}
}

func (p *dbmlParser) column(t *Table) error {
	name, err := p.name()
	if err != nil {
		return err
	}
	c := &Column{Name: name}
	c.Type, err = p.typeText()
	if err != nil {
		return err
	}
	if p.is("[") {
		settings, err := p.settings()
		if err != nil {
			return err
		}
		for _, s := range settings {
			switch s.key {
			case "pk", "primary key":
				c.PK = true
			case "increment":
				c.Increment = true
			case "not null":
				c.NotNull = true
			case "unique":
				c.Unique = true
			case "note":
				if len(s.val) > 0 {
					c.Note = s.val[0].text
				}
			case "default":
				c.Default = defaultOf(s.val)
			case "ref":
				r, err := p.inlineRef(t.Name, c.Name, s.val)
				if err != nil {
					return err
				}
				p.refs = append(p.refs, r)
			}
		}
	}
	t.Columns = append(t.Columns, c)
	if t := p.peek(); t.kind != tNewline && !(t.kind == tPunct && t.text == "}") {
		return p.errorf("unexpected %q after column %s", t.text, name)
	}

	return nil
}

// typeText reads a column type: varchar(255), decimal(10, 2), int[], "timestamp with time zone", schema.enum.
func (p *dbmlParser) typeText() (string, error) {
	var b strings.Builder
	for {
		t := p.peek()
		switch {
		case t.kind == tNewline || t.kind == tEOF || t.kind == tPunct && t.text == "}":
			if b.Len() == 0 {
				return "", p.errorf("the column has no type")
			}
			return b.String(), nil
		case t.kind == tPunct && t.text == "[":
			if p.peekAt(1).text != "]" {
				return b.String(), nil
			}
			p.next()
			p.next()
			b.WriteString("[]")
		case t.kind == tPunct && t.text == ".":
			p.next()
			b.Reset() // schema.type: the type
		case t.kind == tPunct && t.text == "(":
			p.next()
			b.WriteString("(")
			for !p.is(")") {
				a := p.next()
				if a.kind == tEOF || a.kind == tNewline {
					return "", p.errorf("unclosed ( in a type")
				}
				b.WriteString(a.text)
			}
			p.next()
			b.WriteString(")")
		default:
			p.next()
			if b.Len() > 0 && !strings.HasSuffix(b.String(), ")") {
				b.WriteString(" ")
			}
			b.WriteString(t.text)
		}
	}
}

// settings reads [key, key: value, ...].
func (p *dbmlParser) settings() ([]setting, error) {
	if err := p.expect("["); err != nil {
		return nil, err
	}
	var list []setting
	for {
		p.skipNewlines()
		if p.accept("]") {
			return list, nil
		}
		var words []string
		for !p.is(":") && !p.is(",") && !p.is("]") {
			t := p.next()
			if t.kind == tEOF {
				return nil, p.errorf("unclosed [")
			}
			if t.kind != tNewline {
				words = append(words, strings.ToLower(t.text))
			}
		}
		s := setting{key: strings.Join(words, " ")}
		if p.accept(":") {
			depth := 0
			for depth > 0 || !p.is(",") && !p.is("]") {
				t := p.next()
				switch {
				case t.kind == tEOF:
					return nil, p.errorf("unclosed [")
				case t.kind == tPunct && t.text == "(":
					depth++
				case t.kind == tPunct && t.text == ")":
					depth--
				}
				if t.kind != tNewline {
					s.val = append(s.val, t)
				}
			}
		}
		list = append(list, s)
		p.accept(",")
	}
}

// defaultOf reads a default value: 'text', 42, -1.5, true, null, `now()`.
func defaultOf(val []token) *Default {
	if len(val) == 0 {
		return nil
	}
	t := val[0]
	switch {
	case t.kind == tString:
		return &Default{Kind: DefaultString, Value: t.text}
	case t.kind == tExpr:
		return exprDefault(t.text)
	case t.kind == tNumber:
		return &Default{Kind: DefaultNumber, Value: t.text}
	case t.kind == tPunct && t.text == "-" && len(val) > 1 && val[1].kind == tNumber:
		return &Default{Kind: DefaultNumber, Value: "-" + val[1].text}
	case strings.EqualFold(t.text, "true") || strings.EqualFold(t.text, "false"):
		return &Default{Kind: DefaultBool, Value: strings.ToLower(t.text)}
	case strings.EqualFold(t.text, "null"):
		return &Default{Kind: DefaultNull}
	}
	text := ""
	for _, v := range val {
		text += v.text
	}

	return exprDefault(text)
}

// exprDefault recognizes the expressions every database writes in its own way.
func exprDefault(expr string) *Default {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(expr), " ", "")) {
	case "now()", "current_timestamp", "current_timestamp()", "getdate()", "sysdate", "systimestamp",
		"localtimestamp", "now", "datetime('now')", "sysdatetime()", "transaction_timestamp()":
		return &Default{Kind: DefaultNow}
	case "current_date", "curdate()", "current_date()":
		return &Default{Kind: DefaultNow}
	case "gen_random_uuid()", "uuid()", "uuid_generate_v4()", "newid()", "uuid_v4()":
		return &Default{Kind: DefaultUUID}
	}

	return &Default{Kind: DefaultExpr, Value: strings.TrimSpace(expr)}
}

func (p *dbmlParser) indexes(t *Table) error {
	for {
		p.skipNewlines()
		if p.accept("}") {
			return nil
		}
		var cols []string
		expr := false
		if p.accept("(") {
			for !p.accept(")") {
				tok := p.next()
				switch {
				case tok.kind == tEOF:
					return p.errorf("unclosed (")
				case tok.kind == tExpr:
					expr = true
				case tok.kind == tIdent:
					cols = append(cols, tok.text)
				}
			}
		} else {
			tok := p.next()
			expr = tok.kind == tExpr
			cols = []string{tok.text}
		}
		ix := &Index{Columns: cols}
		pk := false
		if p.is("[") {
			settings, err := p.settings()
			if err != nil {
				return err
			}
			for _, s := range settings {
				switch s.key {
				case "pk", "primary key":
					pk = true
				case "unique":
					ix.Unique = true
				case "name":
					if len(s.val) > 0 {
						ix.Name = s.val[0].text
					}
				}
			}
		}
		switch {
		case expr: // an index on an expression has no portable form
		case pk:
			t.Primary = cols
		default:
			t.Indexes = append(t.Indexes, ix)
		}
		p.skipToEnd()
	}
}

func (p *dbmlParser) enum() error {
	p.next()
	name, err := p.qualified()
	if err != nil {
		return err
	}
	e := &Enum{Name: name}
	if err := p.expect("{"); err != nil {
		return err
	}
	for {
		p.skipNewlines()
		if p.accept("}") {
			break
		}
		v, err := p.name()
		if err != nil {
			return err
		}
		e.Values = append(e.Values, v)
		if p.is("[") {
			if _, err := p.settings(); err != nil {
				return err
			}
		}
	}
	p.m.Enums = append(p.m.Enums, e)

	return nil
}

func (p *dbmlParser) ref() error {
	p.next()
	name := ""
	if !p.is(":") && !p.is("{") {
		var err error
		if name, err = p.name(); err != nil {
			return err
		}
	}
	if p.accept(":") {
		return p.refLine(name)
	}
	if err := p.expect("{"); err != nil {
		return err
	}
	for {
		p.skipNewlines()
		if p.accept("}") {
			return nil
		}
		if err := p.refLine(name); err != nil {
			return err
		}
	}
}

func (p *dbmlParser) refLine(name string) error {
	r := dbmlRef{name: name, line: p.peek().line}
	var err error
	if r.from, err = p.endpoint(); err != nil {
		return err
	}
	op := p.next()
	switch op.text {
	case ">", "<", "-", "<>":
		r.op = op.text
	default:
		return p.errorf("expected >, <, - or <> in a reference, found %q", op.text)
	}
	if r.to, err = p.endpoint(); err != nil {
		return err
	}
	if p.is("[") {
		if r.settings, err = p.settings(); err != nil {
			return err
		}
	}
	p.refs = append(p.refs, r)

	return nil
}

// endpoint reads table.column, schema.table.column or table.(a, b).
func (p *dbmlParser) endpoint() (endpoint, error) {
	var parts []string
	for {
		name, err := p.name()
		if err != nil {
			return endpoint{}, err
		}
		parts = append(parts, name)
		if !p.accept(".") {
			break
		}
		if p.accept("(") {
			var cols []string
			for !p.accept(")") {
				t := p.next()
				if t.kind == tEOF || t.kind == tNewline {
					return endpoint{}, p.errorf("unclosed (")
				}
				if t.kind == tIdent {
					cols = append(cols, t.text)
				}
			}
			return endpoint{table: parts[len(parts)-1], cols: cols}, nil
		}
	}
	if len(parts) < 2 {
		return endpoint{}, p.errorf("a reference needs table.column, found %s", parts[0])
	}

	return endpoint{table: parts[len(parts)-2], cols: parts[len(parts)-1:]}, nil
}

func (p *dbmlParser) inlineRef(table, column string, val []token) (dbmlRef, error) {
	sub := &dbmlParser{parser: parser{toks: append(append([]token{}, val...), token{kind: tNewline}, token{kind: tEOF})}}
	r := dbmlRef{from: endpoint{table: table, cols: []string{column}}, line: p.peek().line}
	op := sub.next()
	switch op.text {
	case ">", "<", "-", "<>":
		r.op = op.text
	default:
		return r, p.errorf("expected >, <, - or <> in ref of %s.%s", table, column)
	}
	var err error
	r.to, err = sub.endpoint()

	return r, err
}

func (p *dbmlParser) resolve(name string) string {
	if real, ok := p.aliases[strings.ToLower(name)]; ok {
		return real
	}
	return name
}

// finish turns the references into foreign keys and junction tables.
func (p *dbmlParser) finish() error {
	for _, r := range p.refs {
		if p.partials[strings.ToLower(r.from.table)] != nil {
			continue // copied to the tables that use the partial
		}
		from, to := r.from, r.to
		from.table, to.table = p.resolve(from.table), p.resolve(to.table)
		if r.op == "<" {
			from, to = to, from
		}
		if r.op == "<>" {
			if err := p.junction(from, to); err != nil {
				return err
			}
			continue
		}
		ref := &Ref{Name: r.name, Table: from.table, Columns: from.cols, RefTable: to.table, RefColumns: to.cols}
		for _, s := range r.settings {
			action := ""
			for _, v := range s.val {
				action += " " + v.text
			}
			switch s.key {
			case "delete":
				ref.OnDelete = strings.TrimSpace(action)
			case "update":
				ref.OnUpdate = strings.TrimSpace(action)
			}
		}
		// the same reference written twice (inline and as Ref:) is one foreign key
		if i := slices.IndexFunc(p.m.Refs, func(o *Ref) bool {
			return o.Table == ref.Table && o.RefTable == ref.RefTable &&
				slices.Equal(o.Columns, ref.Columns) && slices.Equal(o.RefColumns, ref.RefColumns)
		}); i >= 0 {
			old := p.m.Refs[i]
			old.Name = cmp.Or(ref.Name, old.Name)
			old.OnDelete = cmp.Or(ref.OnDelete, old.OnDelete)
			old.OnUpdate = cmp.Or(ref.OnUpdate, old.OnUpdate)
			continue
		}
		p.m.Refs = append(p.m.Refs, ref)
	}

	return nil
}

// junction makes the table of a many-to-many reference.
func (p *dbmlParser) junction(a, b endpoint) error {
	ta, tb := p.m.Table(a.table), p.m.Table(b.table)
	if ta == nil || tb == nil {
		return p.errorf("reference %s <> %s: unknown table", a.table, b.table)
	}

	return p.m.junction("", ta, a.cols, tb, b.cols)
}

// plainType is the type of a column that references a column of typ: serial becomes integer.
func plainType(m *Model, typ string) string {
	st := m.resolve(typ)
	if !st.increment {
		return typ
	}
	switch st.typ {
	case schema.Int16:
		return "smallint"
	case schema.Int64:
		return "bigint"
	}

	return "integer"
}
