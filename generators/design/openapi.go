// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package design

import (
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// ParseOpenAPI reads the data model of an OpenAPI 3 (components.schemas) or
// Swagger 2 (definitions) document, YAML or JSON:
//   - an object schema is a table: User -> users, its properties the columns
//     (snake_case), required ones NOT NULL; allOf joins the properties of its parts;
//   - id is the primary key (an integer id is auto-increment), x-primary-key: true
//     marks another; a table without one gets "id integer";
//   - string formats: date, date-time, time, uuid, byte/binary; maxLength makes varchar(n);
//     integer int64 is bigint; number float is real, double is double precision, else numeric;
//     an inline enum of strings is an enum type <table>_<column>, a schema of an enum is an enum type;
//     an inline object, a map (additionalProperties) or an array of objects is json;
//     an array of scalars is an array type;
//   - a property that is a $ref to an object (customer: $ref Customer) is a foreign key
//     customer_id (or the customerId / customer_id property already there);
//     an array of $ref (items: [$ref Order]) puts the key into the other table, as ParseMermaid does.
func ParseOpenAPI(src string) (*Model, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		return nil, fmt.Errorf("openapi: %w", err)
	}
	if len(doc.Content) == 0 {
		return nil, fmt.Errorf("openapi: empty document")
	}
	root := doc.Content[0]
	schemas := mapGet(mapGet(root, "components"), "schemas")
	prefix := "#/components/schemas/"
	if schemas == nil {
		schemas, prefix = mapGet(root, "definitions"), "#/definitions/"
	}
	if schemas == nil || schemas.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("openapi: no components.schemas (or definitions) in the document")
	}

	o := &openAPI{p: &mermaidParser{m: &Model{}, byID: map[string]*mermaidEntity{}}, prefix: prefix,
		byName: map[string]*yaml.Node{}, tables: map[string]*mermaidEntity{}}
	for i := 0; i+1 < len(schemas.Content); i += 2 {
		o.names = append(o.names, schemas.Content[i].Value)
		o.byName[schemas.Content[i].Value] = schemas.Content[i+1]
	}
	if err := o.read(); err != nil {
		return nil, err
	}
	if len(o.p.order) == 0 {
		return nil, fmt.Errorf("openapi: no object schemas with properties")
	}
	if err := o.p.finish(); err != nil {
		return nil, err
	}
	o.p.m.Refs = append(o.p.m.Refs, o.refs...)

	return o.p.m, nil
}

type openAPI struct {
	p      *mermaidParser
	prefix string
	names  []string // schemas in the order of the document
	byName map[string]*yaml.Node
	tables map[string]*mermaidEntity // schema name -> its table
	refs   []*Ref
	// foreign keys to set when all the tables are there
	pending []openAPIRef
}

type openAPIRef struct {
	child  *mermaidEntity
	column *Column
	target string
}

// mapGet is the value of key in a mapping node, or nil.
func mapGet(n *yaml.Node, key string) *yaml.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
		n = n.Content[0]
	}
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}

	return nil
}

func str(n *yaml.Node) string {
	if n == nil || n.Kind != yaml.ScalarNode {
		return ""
	}

	return n.Value
}

// refName is the schema a $ref points to, "" for another document
func (o *openAPI) refName(n *yaml.Node) string {
	ref := str(mapGet(n, "$ref"))
	if name, ok := strings.CutPrefix(ref, o.prefix); ok {
		return name
	}

	return ""
}

// single is the one $ref of allOf/oneOf/anyOf (oneOf [$ref, {type: null}] too), or ""
func (o *openAPI) single(n *yaml.Node) string {
	if name := o.refName(n); name != "" {
		return name
	}
	for _, key := range []string{"allOf", "oneOf", "anyOf"} {
		list := mapGet(n, key)
		if list == nil || list.Kind != yaml.SequenceNode {
			continue
		}
		var found string
		for _, part := range list.Content {
			if name := o.refName(part); name != "" {
				if found != "" {
					return ""
				}
				found = name
			} else if str(mapGet(part, "type")) != "null" {
				return ""
			}
		}
		return found
	}

	return ""
}

// isTable: an object schema with properties (own or of allOf)
func (o *openAPI) isTable(name string) bool {
	n := o.byName[name]
	if n == nil {
		return false
	}
	if mapGet(n, "properties") != nil {
		return true
	}
	if list := mapGet(n, "allOf"); list != nil {
		for _, part := range list.Content {
			if mapGet(part, "properties") != nil || o.isTable(o.refName(part)) {
				return true
			}
		}
	}

	return false
}

// plural makes a simple English plural: user -> users, category -> categories, box -> boxes.
func plural(name string) string {
	low := strings.ToLower(name)
	switch {
	case strings.HasSuffix(low, "s") || strings.HasSuffix(low, "x") || strings.HasSuffix(low, "ch") || strings.HasSuffix(low, "sh"):
		if strings.HasSuffix(low, "ss") || !strings.HasSuffix(low, "s") {
			return name + "es"
		}
		return name // already plural
	case strings.HasSuffix(low, "y") && len(name) > 1 && !strings.ContainsRune("aeiou", rune(low[len(low)-2])):
		return name[:len(name)-1] + "ies"
	}

	return name + "s"
}

func (o *openAPI) read() error {
	bases := o.onlyBases()
	for _, name := range o.names {
		n := o.byName[name]
		if !o.isTable(name) || bases[name] {
			if values := mapGet(n, "enum"); values != nil && str(mapGet(n, "type")) != "integer" {
				o.p.m.Enums = append(o.p.m.Enums, &Enum{Name: schema.Snake(name), Values: scalars(values)})
			}
			continue
		}
		e := o.p.entity(name)
		e.table.Name = schema.Snake(plural(name))
		e.table.Note = strings.TrimSpace(str(mapGet(n, "description")))
		o.tables[name] = e
	}

	for _, name := range o.names {
		e := o.tables[name]
		if e == nil {
			continue
		}
		if err := o.columns(e, o.byName[name], map[string]bool{name: true}); err != nil {
			return fmt.Errorf("openapi: schema %s: %w", name, err)
		}
		if len(e.table.PrimaryKey()) == 0 && e.table.Column("id") == nil {
			e.table.Columns = append([]*Column{{Name: "id", Type: "integer", PK: true}}, e.table.Columns...)
		}
	}

	return o.foreignKeys()
}

// onlyBases are the object schemas used only as parts of allOf (BaseEntity):
// their properties go into the tables made of them, they get no table.
func (o *openAPI) onlyBases() map[string]bool {
	inAllOf, elsewhere := map[string]bool{}, map[string]bool{}
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n == nil {
			return
		}
		if name := o.refName(n); name != "" {
			elsewhere[name] = true
		}
		if n.Kind != yaml.MappingNode {
			for _, c := range n.Content {
				walk(c)
			}
			return
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, v := n.Content[i].Value, n.Content[i+1]
			// allOf of a base and own properties: the base is a part; allOf of one $ref is a reference
			if key == "allOf" && v.Kind == yaml.SequenceNode && len(v.Content) > 1 {
				for _, part := range v.Content {
					if name := o.refName(part); name != "" {
						inAllOf[name] = true
					} else {
						walk(part)
					}
				}
				continue
			}
			walk(v)
		}
	}
	for _, name := range o.names {
		walk(o.byName[name])
	}
	bases := map[string]bool{}
	for name := range inAllOf {
		if !elsewhere[name] {
			bases[name] = true
		}
	}

	return bases
}

func scalars(n *yaml.Node) []string {
	var list []string
	if n == nil {
		return nil
	}
	for _, v := range n.Content {
		if v.Kind == yaml.ScalarNode && v.Tag != "!!null" {
			list = append(list, v.Value)
		}
	}

	return list
}

// columns adds the properties of schema n (and of its allOf parts) to e.
func (o *openAPI) columns(e *mermaidEntity, n *yaml.Node, seen map[string]bool) error {
	if list := mapGet(n, "allOf"); list != nil {
		for _, part := range list.Content {
			if ref := o.refName(part); ref != "" {
				if seen[ref] {
					continue
				}
				seen[ref] = true
				if err := o.columns(e, o.byName[ref], seen); err != nil {
					return err
				}
				continue
			}
			if err := o.columns(e, part, seen); err != nil {
				return err
			}
		}
	}

	required := map[string]bool{}
	for _, r := range scalars(mapGet(n, "required")) {
		required[r] = true
	}
	props := mapGet(n, "properties")
	if props == nil {
		return nil
	}
	for i := 0; i+1 < len(props.Content); i += 2 {
		name, prop := props.Content[i].Value, props.Content[i+1]
		if err := o.property(e, name, prop, required[name]); err != nil {
			return fmt.Errorf("property %s: %w", name, err)
		}
	}

	return nil
}

func (o *openAPI) property(e *mermaidEntity, name string, prop *yaml.Node, required bool) error {
	col := schema.Snake(name)
	t := e.table

	// a reference to another table: its key
	if ref := o.single(prop); ref != "" && o.tables[ref] != nil {
		keyName := schema.Snake(singular(name)) + "_id"
		c := t.Column(keyName)
		if c == nil {
			c = &Column{Name: keyName, NotNull: required && !nullable(prop)}
			t.Columns = append(t.Columns, c)
		} else if required && !nullable(prop) {
			c.NotNull = true
		}
		c.Note = strings.TrimSpace(str(mapGet(prop, "description")))
		o.pending = append(o.pending, openAPIRef{child: e, column: c, target: ref})
		return nil
	}
	// an array of a table: the key is in the other table
	if str(mapGet(prop, "type")) == "array" {
		if ref := o.single(mapGet(prop, "items")); ref != "" && o.tables[ref] != nil {
			o.p.rels = append(o.p.rels, mermaidRel{left: o.id(e), lCard: "||", rCard: "o{", right: o.id(o.tables[ref]),
				label: name})
			return nil
		}
	}

	c := t.Column(col)
	if c != nil && c.Type != "" {
		return nil // given by an allOf part or as the key of a reference
	}
	if c == nil {
		c = &Column{Name: col}
		t.Columns = append(t.Columns, c)
	}
	c.NotNull = required && !nullable(prop)
	c.Note = strings.TrimSpace(str(mapGet(prop, "description")))
	c.Type = o.columnType(t, col, prop)
	if col == "id" || str(mapGet(prop, "x-primary-key")) == "true" {
		c.PK = true
	}
	if d := mapGet(prop, "default"); d != nil && d.Kind == yaml.ScalarNode {
		c.Default = yamlDefault(d)
	}

	return nil
}

func nullable(n *yaml.Node) bool {
	if str(mapGet(n, "nullable")) == "true" {
		return true
	}
	if t := mapGet(n, "type"); t != nil && t.Kind == yaml.SequenceNode {
		for _, v := range t.Content {
			if v.Value == "null" {
				return true
			}
		}
	}

	return false
}

// typeOf is the type of a schema; a list of types (3.1: [string, "null"]) gives its first not null
func typeOf(n *yaml.Node) string {
	t := mapGet(n, "type")
	if t == nil {
		return ""
	}
	if t.Kind == yaml.SequenceNode {
		for _, v := range t.Content {
			if v.Value != "null" {
				return v.Value
			}
		}
		return ""
	}

	return t.Value
}

func (o *openAPI) columnType(t *Table, col string, prop *yaml.Node) string {
	if ref := o.single(prop); ref != "" {
		target := o.byName[ref]
		if target == nil {
			return "json"
		}
		if mapGet(target, "enum") != nil && typeOf(target) != "integer" {
			return schema.Snake(ref)
		}
		return o.columnType(t, col, target)
	}

	switch typeOf(prop) {
	case "integer":
		if str(mapGet(prop, "format")) == "int64" {
			return "bigint"
		}
		return "integer"
	case "number":
		switch str(mapGet(prop, "format")) {
		case "float":
			return "real"
		case "double":
			return "double precision"
		}
		return "numeric"
	case "boolean":
		return "boolean"
	case "string":
		if values := mapGet(prop, "enum"); values != nil {
			name := t.Name + "_" + col
			if o.p.m.Enum(name) == nil {
				o.p.m.Enums = append(o.p.m.Enums, &Enum{Name: name, Values: scalars(values)})
			}
			return name
		}
		switch str(mapGet(prop, "format")) {
		case "date":
			return "date"
		case "date-time":
			return "timestamp"
		case "time":
			return "time"
		case "uuid":
			return "uuid"
		case "byte", "binary":
			return "bytea"
		}
		if n, err := strconv.Atoi(str(mapGet(prop, "maxLength"))); err == nil && n > 0 {
			return "varchar(" + strconv.Itoa(n) + ")"
		}
		return "text"
	case "array":
		items := mapGet(prop, "items")
		if items == nil || o.single(items) != "" && o.byName[o.single(items)] != nil && o.isTable(o.single(items)) {
			return "json"
		}
		switch it := o.columnType(t, col, items); it {
		case "json":
			return "json"
		default:
			if o.p.m.Enum(it) != nil || strings.HasSuffix(it, "]") {
				return "json"
			}
			return it + "[]"
		}
	}

	return "json"
}

func yamlDefault(n *yaml.Node) *Default {
	switch n.Tag {
	case "!!null":
		return &Default{Kind: DefaultNull}
	case "!!bool":
		return &Default{Kind: DefaultBool, Value: n.Value}
	case "!!int", "!!float":
		return &Default{Kind: DefaultNumber, Value: n.Value}
	}

	return &Default{Kind: DefaultString, Value: n.Value}
}

// foreignKeys makes the references of the $ref properties to the keys of their tables.
func (o *openAPI) foreignKeys() error {
	// Customer.orders: [Order] and Order.customer: Customer are one relationship
	rels := o.p.rels[:0]
	for _, rel := range o.p.rels {
		parent, child := o.p.byID[rel.left], o.p.byID[rel.right]
		dup := false
		for _, r := range o.pending {
			if r.child == child && o.tables[r.target] == parent {
				dup = true
				break
			}
		}
		if !dup {
			rels = append(rels, rel)
		}
	}
	o.p.rels = rels

	for _, r := range o.pending {
		parent := o.tables[r.target].table
		pk := parent.PrimaryKey()
		if len(pk) == 0 && parent.Column("id") != nil {
			pk = []string{"id"}
		}
		if len(pk) != 1 {
			return fmt.Errorf("openapi: %s.%s references %s, which has %d key columns", r.child.table.Name,
				r.column.Name, parent.Name, len(pk))
		}
		key := parent.Column(pk[0])
		if key == nil {
			return fmt.Errorf("openapi: %s.%s references %s, whose key column %s is not among its columns",
				r.child.table.Name, r.column.Name, parent.Name, pk[0])
		}
		if r.column.Type == "" {
			r.column.Type = plainType(o.p.m, key.Type)
			if key.Type == "integer" && strings.EqualFold(key.Name, "id") {
				r.column.Type = "integer"
			}
		}
		r.child.used[strings.ToLower(r.column.Name)] = true
		ref := &Ref{Table: r.child.table.Name, Columns: []string{r.column.Name}, RefTable: parent.Name, RefColumns: []string{key.Name}}
		if !r.column.NotNull {
			ref.OnDelete = "set null"
		}
		o.refs = append(o.refs, ref)
	}

	return nil
}

// id of an entity in the parser
func (o *openAPI) id(e *mermaidEntity) string {
	for id, x := range o.p.byID {
		if x == e {
			return id
		}
	}

	return e.table.Name
}
