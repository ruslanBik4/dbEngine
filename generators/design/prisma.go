// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package design

import (
	"slices"
	"strings"
)

// ParsePrisma reads a Prisma schema (https://www.prisma.io/docs/orm/prisma-schema):
// the datasource provider, models and enums with @id, @unique, @default, @map,
// @db.* native types, @relation, @@id, @@unique, @@index and @@map. /// comments
// become notes. An implicit many-to-many relation (list fields on both sides
// without @relation fields) becomes a junction table.
func ParsePrisma(src string) (*Model, error) {
	toks, err := lex(src, lexOptions{doubleIsString: true, docComments: true})
	if err != nil {
		return nil, err
	}
	p := &prismaParser{parser: parser{toks: toks}, m: &Model{}}
	if err := p.parse(); err != nil {
		return nil, err
	}

	return p.m, p.finish()
}

type prismaField struct {
	name, column string
	typ          string // as written, without ? and []
	optional     bool
	list         bool
	attrs        []prismaAttr
	note         string
}

type prismaAttr struct {
	name string    // id, default, db.VarChar, @@index ...
	args [][]token // arguments split by top-level commas
}

type prismaModel struct {
	name, table string
	fields      []*prismaField
	attrs       []prismaAttr // @@ attributes
	note        string
}

type prismaParser struct {
	parser
	m      *Model
	models []*prismaModel
	enums  map[string]*prismaEnum
}

type prismaEnum struct {
	name   string            // in the database
	values map[string]string // Prisma name -> database value
}

func (p *prismaParser) parse() error {
	p.enums = map[string]*prismaEnum{}
	for {
		p.skipNewlines()
		t := p.peek()
		if t.kind == tEOF {
			return nil
		}
		if t.kind != tIdent {
			return p.errorf("unexpected %q", t.text)
		}
		p.next()
		name, err := p.name()
		if err != nil {
			return err
		}
		if err := p.expect("{"); err != nil {
			return err
		}
		switch t.text {
		case "datasource":
			err = p.datasource()
		case "model":
			err = p.model(name, t.doc)
		case "enum":
			err = p.enum(name, t.doc)
		default: // generator, type, view
			err = p.skipBlock()
		}
		if err != nil {
			return err
		}
	}
}

func (p *prismaParser) datasource() error {
	for {
		p.skipNewlines()
		if p.accept("}") {
			return nil
		}
		key, err := p.name()
		if err != nil {
			return err
		}
		if p.accept("=") && key == "provider" && p.peek().kind == tString {
			p.m.Database = p.next().text
		}
		p.skipLine()
	}
}

func (p *prismaParser) enum(name, doc string) error {
	e := &Enum{Name: name}
	pe := &prismaEnum{name: name, values: map[string]string{}}
	mapped := ""
	for {
		p.skipNewlines()
		if p.accept("}") {
			break
		}
		if p.is("@@") {
			p.next()
			a, err := p.attr()
			if err != nil {
				return err
			}
			if a.name == "map" {
				mapped = a.text(0)
			}
			continue
		}
		v, err := p.name()
		if err != nil {
			return err
		}
		key := v
		for p.is("@") {
			p.next()
			a, err := p.attr()
			if err != nil {
				return err
			}
			if a.name == "map" {
				v = a.text(0)
			}
		}
		e.Values = append(e.Values, v)
		pe.values[key] = v
	}
	if mapped != "" {
		e.Name, pe.name = mapped, mapped
	}
	p.enums[name] = pe
	p.m.Enums = append(p.m.Enums, e)
	_ = doc

	return nil
}

func (p *prismaParser) model(name, doc string) error {
	pm := &prismaModel{name: name, table: name, note: doc}
	for {
		p.skipNewlines()
		if p.accept("}") {
			break
		}
		if p.is("@@") {
			p.next()
			a, err := p.attr()
			if err != nil {
				return err
			}
			pm.attrs = append(pm.attrs, a)
			if a.name == "map" {
				pm.table = a.text(0)
			}
			continue
		}
		note := p.peek().doc
		fname, err := p.name()
		if err != nil {
			return err
		}
		f := &prismaField{name: fname, column: fname, note: note}
		typ, err := p.name()
		if err != nil {
			return err
		}
		f.typ = typ
		if typ == "Unsupported" && p.accept("(") { // Unsupported("circle")
			f.typ = p.next().text
			if err := p.expect(")"); err != nil {
				return err
			}
		}
		if p.is("[") && p.peekAt(1).text == "]" {
			p.next()
			p.next()
			f.list = true
		}
		f.optional = p.accept("?")
		for p.is("@") {
			p.next()
			a, err := p.attr()
			if err != nil {
				return err
			}
			f.attrs = append(f.attrs, a)
			if a.name == "map" {
				f.column = a.text(0)
			}
		}
		pm.fields = append(pm.fields, f)
		if t := p.peek(); t.kind != tNewline && !(t.kind == tPunct && t.text == "}") {
			return p.errorf("unexpected %q after field %s", t.text, fname)
		}
	}
	for _, a := range pm.attrs {
		if a.name == "ignore" {
			return nil
		}
	}
	p.models = append(p.models, pm)

	return nil
}

// attr reads name(args) after @ or @@; the name may be db.VarChar.
func (p *prismaParser) attr() (prismaAttr, error) {
	name, err := p.name()
	if err != nil {
		return prismaAttr{}, err
	}
	for p.is(".") {
		p.next()
		part, err := p.name()
		if err != nil {
			return prismaAttr{}, err
		}
		name += "." + part
	}
	a := prismaAttr{name: name}
	if !p.accept("(") {
		return a, nil
	}
	depth := 0
	var arg []token
	for {
		t := p.next()
		switch {
		case t.kind == tEOF:
			return a, p.errorf("unclosed ( in @%s", name)
		case t.kind == tNewline:
			continue
		case t.kind == tPunct && (t.text == "(" || t.text == "["):
			depth++
		case t.kind == tPunct && t.text == ")" && depth == 0:
			if len(arg) > 0 {
				a.args = append(a.args, arg)
			}
			return a, nil
		case t.kind == tPunct && (t.text == ")" || t.text == "]"):
			depth--
		case t.kind == tPunct && t.text == "," && depth == 0:
			a.args = append(a.args, arg)
			arg = nil
			continue
		}
		arg = append(arg, t)
	}
}

// text returns the text of the first token of argument i.
func (a prismaAttr) text(i int) string {
	if i < len(a.args) && len(a.args[i]) > 0 {
		return a.args[i][0].text
	}
	return ""
}

// named returns the tokens of the argument key: value, without the key.
func (a prismaAttr) named(key string) []token {
	for _, arg := range a.args {
		if len(arg) > 1 && arg[0].text == key && arg[1].text == ":" {
			return arg[2:]
		}
	}
	return nil
}

// fields returns the names of a [a, b] list or of the positional first argument.
func (a prismaAttr) fields(key string) []string {
	list := a.named(key)
	if list == nil && len(a.args) > 0 && (len(a.args[0]) < 2 || a.args[0][1].text != ":") {
		list = a.args[0]
	}
	var names []string
	for i := 0; i < len(list); i++ {
		t := list[i]
		if t.kind == tIdent {
			names = append(names, t.text)
			if i+1 < len(list) && list[i+1].text == "(" { // sort: Desc, length: 10
				for i < len(list) && list[i].text != ")" {
					i++
				}
			}
		}
	}
	return names
}

var prismaNative = map[string]string{
	"doubleprecision": "double precision", "unsignedint": "int", "unsignedbigint": "bigint",
	"unsignedsmallint": "smallint", "unsignedtinyint": "smallint", "unsignedmediumint": "int",
	"timestamptz": "timestamptz", "timetz": "time", "integer": "integer", "int": "int",
	"datetime": "datetime", "datetime2": "datetime2", "nvarchar": "nvarchar",
}

// fieldType returns the column type of a scalar field.
func fieldType(f *prismaField) string {
	typ := f.typ
	for _, a := range f.attrs {
		native, ok := strings.CutPrefix(a.name, "db.")
		if !ok {
			continue
		}
		low := strings.ToLower(native)
		typ = low
		if mapped, ok := prismaNative[low]; ok {
			typ = mapped
		}
		var args []string
		for _, arg := range a.args {
			if len(arg) > 0 {
				args = append(args, arg[0].text)
			}
		}
		if len(args) > 0 && !strings.Contains(low, "time") { // Timestamptz(6): the precision of seconds
			typ += "(" + strings.Join(args, ",") + ")"
		}
	}
	if f.list {
		typ += "[]"
	}

	return typ
}

func (p *prismaParser) modelByName(name string) *prismaModel {
	for _, pm := range p.models {
		if pm.name == name {
			return pm
		}
	}
	return nil
}

func (pm *prismaModel) column(field string) string {
	for _, f := range pm.fields {
		if f.name == field {
			return f.column
		}
	}
	return field
}

func (pm *prismaModel) columns(fields []string) []string {
	cols := make([]string, len(fields))
	for i, f := range fields {
		cols[i] = pm.column(f)
	}
	return cols
}

func (p *prismaParser) finish() error {
	type pair struct{ a, b string }
	implicit := map[pair]bool{}
	for _, pm := range p.models {
		t := &Table{Name: pm.table, Note: pm.note}
		for _, f := range pm.fields {
			if f.attrsHave("ignore") {
				continue
			}
			if other := p.modelByName(f.typ); other != nil {
				for _, a := range f.attrs {
					if a.name != "relation" {
						continue
					}
					if fields := a.fields("fields"); len(fields) > 0 {
						p.m.Refs = append(p.m.Refs, &Ref{
							Table: pm.table, Columns: pm.columns(fields),
							RefTable: other.table, RefColumns: other.columns(a.fields("references")),
							OnDelete: tokenText(a.named("onDelete")), OnUpdate: tokenText(a.named("onUpdate")),
						})
						if m := a.named("map"); len(m) > 0 {
							p.m.Refs[len(p.m.Refs)-1].Name = m[0].text
						}
					}
				}
				if f.list && other.listOf(pm.name) && !f.hasRelationFields() {
					names := []string{pm.name, other.name}
					slices.Sort(names)
					implicit[pair{names[0], names[1]}] = true
				}
				continue
			}
			c := &Column{Name: f.column, Type: fieldType(f), Note: f.note, NotNull: !f.optional && !f.list}
			pe := p.enums[f.typ]
			if pe != nil {
				c.Type = pe.name
				if f.list {
					c.Type += "[]"
				}
			}
			for _, a := range f.attrs {
				switch a.name {
				case "id":
					c.PK = true
				case "unique":
					c.Unique = true
				case "default":
					c.Default, c.Increment = prismaDefault(a)
					if pe != nil && c.Default != nil && pe.values[c.Default.Value] != "" {
						c.Default.Value = pe.values[c.Default.Value]
					}
				}
			}
			t.Columns = append(t.Columns, c)
		}
		for _, a := range pm.attrs {
			switch a.name {
			case "id":
				t.Primary = pm.columns(a.fields("fields"))
			case "unique", "index":
				ix := &Index{Columns: pm.columns(a.fields("fields")), Unique: a.name == "unique"}
				if m := a.named("map"); len(m) > 0 {
					ix.Name = m[0].text
				} else if n := a.named("name"); len(n) > 0 && a.name == "unique" {
					ix.Name = n[0].text
				}
				t.Indexes = append(t.Indexes, ix)
			}
		}
		p.m.Tables = append(p.m.Tables, t)
	}
	for pr := range implicit {
		a, b := p.modelByName(pr.a), p.modelByName(pr.b)
		if err := p.m.junction("", p.m.Table(a.table), nil, p.m.Table(b.table), nil); err != nil {
			return err
		}
	}
	p.m.Database = map[string]string{"postgresql": "postgres", "cockroachdb": "postgres", "mysql": "mysql",
		"sqlite": "sqlite", "sqlserver": "", "mongodb": ""}[p.m.Database]

	return nil
}

func (f *prismaField) attrsHave(name string) bool {
	return slices.ContainsFunc(f.attrs, func(a prismaAttr) bool { return a.name == name })
}

func (f *prismaField) hasRelationFields() bool {
	for _, a := range f.attrs {
		if a.name == "relation" && len(a.fields("fields")) > 0 {
			return true
		}
	}
	return false
}

// listOf reports a list field of the model named name without relation fields.
func (pm *prismaModel) listOf(name string) bool {
	for _, f := range pm.fields {
		if f.typ == name && f.list && !f.hasRelationFields() {
			return true
		}
	}
	return false
}

func tokenText(toks []token) string {
	if len(toks) == 0 {
		return ""
	}
	// Prisma writes the actions in PascalCase: SetNull, NoAction, Cascade
	var b strings.Builder
	for i, r := range toks[0].text {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}

// prismaDefault reads @default(...): autoincrement(), now(), uuid(), dbgenerated("..."), literals.
func prismaDefault(a prismaAttr) (*Default, bool) {
	if len(a.args) == 0 || len(a.args[0]) == 0 {
		return nil, false
	}
	arg := a.args[0]
	t := arg[0]
	call := len(arg) > 1 && arg[1].text == "("
	switch {
	case call && t.text == "autoincrement":
		return nil, true
	case call && t.text == "dbgenerated":
		if len(arg) > 2 && arg[2].kind == tString {
			return exprDefault(arg[2].text), false
		}
		return nil, false
	case call && (t.text == "uuid" || t.text == "now"):
		return exprDefault(t.text + "()"), false
	case call: // cuid(), nanoid(), ulid(), sequence(): made by Prisma Client
		return nil, false
	case t.kind == tPunct && t.text == "[": // a list
		return nil, false
	case t.kind == tPunct && t.text == "-" && len(arg) > 1:
		return &Default{Kind: DefaultNumber, Value: "-" + arg[1].text}, false
	case t.kind == tIdent && t.text != "true" && t.text != "false": // an enum value
		return &Default{Kind: DefaultString, Value: t.text}, false
	}

	return defaultOf(arg), false
}
