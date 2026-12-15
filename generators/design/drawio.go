// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package design

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// ParseDrawio reads the tables of a draw.io (diagrams.net) diagram: a .drawio
// file (<mxfile>, its pages plain or compressed) or a bare <mxGraphModel>.
//
// Tables are the shapes of the Entity Relation library:
//   - "Table" (shape=table): the title is the table name, each row a column;
//     a row has a key cell (PK, FK, UK, "PK,FK") and the name, with the type
//     in the same cell ("id int") or in a cell of its own;
//   - "Entity" and other lists (swimlane): each line of the list is a column,
//     "id int PK", "+ id: integer", "name varchar(100) NOT NULL".
//
// A column without a type is text; "id" alone is an int primary key.
// Connectors between two rows are foreign keys from the row on the "many"
// end (ERmany, ERzeroToMany, ERoneToMany), else from the row marked FK, else
// from the source of the connector. A connector between tables, not rows,
// gets its key column by the rules of ParseMermaid.
func ParseDrawio(src string) (*Model, error) {
	pages, err := drawioPages(src)
	if err != nil {
		return nil, err
	}
	p := &mermaidParser{m: &Model{}, byID: map[string]*mermaidEntity{}}
	d := &drawio{p: p, tables: map[string]*mermaidEntity{}, columns: map[string]drawioColumn{}}
	for _, cells := range pages {
		d.read(cells)
	}
	if len(p.order) == 0 {
		return nil, fmt.Errorf("the diagram has no tables: draw them with the Entity Relation shapes (Table, Entity)")
	}
	if err := p.finish(); err != nil {
		return nil, err
	}
	for _, r := range d.refs {
		p.m.Refs = append(p.m.Refs, r)
	}

	return p.m, nil
}

type mxCell struct {
	ID       string `xml:"id,attr"`
	Value    string `xml:"value,attr"`
	Style    string `xml:"style,attr"`
	Parent   string `xml:"parent,attr"`
	Source   string `xml:"source,attr"`
	Target   string `xml:"target,attr"`
	Vertex   string `xml:"vertex,attr"`
	Edge     string `xml:"edge,attr"`
	Geometry struct {
		X float64 `xml:"x,attr"`
		Y float64 `xml:"y,attr"`
	} `xml:"mxGeometry"`
}

// mxObject is a UserObject / object: the label and id of its cell
type mxObject struct {
	ID    string `xml:"id,attr"`
	Label string `xml:"label,attr"`
	Cell  mxCell `xml:"mxCell"`
}

type mxGraphModel struct {
	Cells   []mxCell   `xml:"root>mxCell"`
	Users   []mxObject `xml:"root>UserObject"`
	Objects []mxObject `xml:"root>object"`
}

func (g *mxGraphModel) cells() []mxCell {
	cells := g.Cells
	for _, o := range append(g.Users, g.Objects...) {
		c := o.Cell
		c.ID, c.Value = o.ID, o.Label
		cells = append(cells, c)
	}

	return cells
}

type mxDiagram struct {
	Name  string        `xml:"name,attr"`
	Text  string        `xml:",chardata"`
	Model *mxGraphModel `xml:"mxGraphModel"`
}

type mxFile struct {
	Diagrams []mxDiagram `xml:"diagram"`
}

// drawioPages are the cells of every page of the diagram.
func drawioPages(src string) ([][]mxCell, error) {
	src = strings.TrimSpace(src)
	if strings.HasPrefix(src, "<mxGraphModel") || strings.Contains(src[:min(len(src), 200)], "<mxGraphModel") &&
		!strings.Contains(src[:min(len(src), 200)], "<mxfile") {
		var g mxGraphModel
		if err := xml.Unmarshal([]byte(src), &g); err != nil {
			return nil, fmt.Errorf("draw.io: %w", err)
		}
		return [][]mxCell{g.cells()}, nil
	}

	var f mxFile
	if err := xml.Unmarshal([]byte(src), &f); err != nil {
		return nil, fmt.Errorf("draw.io: %w", err)
	}
	if len(f.Diagrams) == 0 {
		return nil, fmt.Errorf("draw.io: no <diagram> in the file")
	}
	var pages [][]mxCell
	for i, d := range f.Diagrams {
		g := d.Model
		if g == nil {
			text, err := inflateDiagram(d.Text)
			if err != nil {
				return nil, fmt.Errorf("draw.io page %d (%s): %w", i+1, d.Name, err)
			}
			g = &mxGraphModel{}
			if err := xml.Unmarshal([]byte(text), g); err != nil {
				return nil, fmt.Errorf("draw.io page %d (%s): %w", i+1, d.Name, err)
			}
		}
		pages = append(pages, g.cells())
	}

	return pages, nil
}

// inflateDiagram decodes a compressed page: base64 of raw deflate of the
// URI-encoded XML. A page that is not compressed is returned as it is.
func inflateDiagram(text string) (string, error) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "<") {
		return text, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil {
		return "", fmt.Errorf("compressed page: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(raw)), 64<<20))
	if err != nil {
		return "", fmt.Errorf("compressed page: %w", err)
	}
	// encodeURIComponent: '+' stays '+'
	out, err := url.PathUnescape(string(data))
	if err != nil {
		return "", fmt.Errorf("compressed page: %w", err)
	}

	return out, nil
}

// style of a cell as key=value pairs; a word alone (swimlane) is a key with value ""
func style(s string) map[string]string {
	m := map[string]string{}
	for _, part := range strings.Split(s, ";") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		if k != "" {
			m[strings.ToLower(k)] = v
		}
	}

	return m
}

var (
	regHTMLBreak = regexp.MustCompile(`(?i)<br\s*/?>|</div>|</p>|</li>|</tr>`)
	regHTMLTag   = regexp.MustCompile(`<[^>]*>`)
)

// text of a value: HTML labels (html=1) without their tags, one line each
func text(value string) string {
	value = regHTMLBreak.ReplaceAllString(value, "\n")
	value = regHTMLTag.ReplaceAllString(value, "")
	value = strings.ReplaceAll(html.UnescapeString(value), " ", " ")

	return strings.TrimSpace(value)
}

type drawioColumn struct {
	entity *mermaidEntity
	column *Column
}

type drawio struct {
	p       *mermaidParser
	tables  map[string]*mermaidEntity // cell id of a table or of a row -> its table
	columns map[string]drawioColumn   // cell id of a row (or of a cell of it) -> the column
	refs    []*Ref
}

var (
	regKeyMarks = regexp.MustCompile(`(?i)^\s*(pk|fk|uk|uq|pk\s*[,|/]\s*fk|fk\s*[,|/]\s*pk|🔑|#)\s*$`)
	regDrawCol  = regexp.MustCompile(`^[+#~-]?\s*("[^"]+"|\x60[^\x60]+\x60|[\p{L}\p{N}_$]+)\s*(?::\s*|\s+)?(.*)$`)
	regFlags    = regexp.MustCompile(`(?i)\b(primary\s+key|pk|fk|foreign\s+key|unique|uk|uq|not\s+null|nn|null|auto_?increment|identity|ai|serial)\b`)
)

func (d *drawio) read(cells []mxCell) {
	byParent := map[string][]mxCell{}
	for _, c := range cells {
		byParent[c.Parent] = append(byParent[c.Parent], c)
	}
	for _, list := range byParent {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].Geometry.Y != list[j].Geometry.Y {
				return list[i].Geometry.Y < list[j].Geometry.Y
			}
			return list[i].Geometry.X < list[j].Geometry.X
		})
	}

	for _, c := range cells {
		if c.Vertex != "1" {
			continue
		}
		st := style(c.Style)
		switch {
		case strings.EqualFold(st["shape"], "table"):
			d.table(c, byParent, true)
		case hasKey(st, "swimlane") && len(byParent[c.ID]) > 0:
			d.table(c, byParent, false)
		}
	}

	for _, c := range cells {
		if c.Edge == "1" && c.Source != "" && c.Target != "" {
			d.edge(c)
		}
	}
}

func hasKey(st map[string]string, key string) bool {
	_, ok := st[key]
	return ok
}

func (d *drawio) table(c mxCell, byParent map[string][]mxCell, rows bool) {
	name := strings.SplitN(text(c.Value), "\n", 2)[0]
	if name == "" {
		name = "table_" + c.ID
	}
	e := d.p.entity(name)
	e.table.Name = schema.Snake(strings.NewReplacer("-", "_", " ", "_").Replace(strings.Trim(name, "`\"[]")))
	d.tables[c.ID] = e

	for _, child := range byParent[c.ID] {
		if rows && strings.EqualFold(style(child.Style)["shape"], "tableRow") {
			var parts []string
			for _, cell := range byParent[child.ID] {
				if t := text(cell.Value); t != "" {
					parts = append(parts, t)
				}
			}
			if col := d.column(e, parts); col != nil {
				d.tables[child.ID] = e
				d.columns[child.ID] = drawioColumn{e, col}
				for _, cell := range byParent[child.ID] {
					d.tables[cell.ID], d.columns[cell.ID] = e, drawioColumn{e, col}
				}
			}
			continue
		}
		// a list: every line a column
		var last *Column
		for _, line := range strings.Split(text(child.Value), "\n") {
			if col := d.column(e, []string{line}); col != nil {
				last = col
			}
		}
		if last != nil {
			d.tables[child.ID], d.columns[child.ID] = e, drawioColumn{e, last}
		}
	}
}

// column adds the column of a row: its cells' texts (key mark, name, type)
func (d *drawio) column(e *mermaidEntity, parts []string) *Column {
	var marks []string
	var words []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "..." {
			continue
		}
		if regKeyMarks.MatchString(p) {
			marks = append(marks, strings.ToLower(p))
			continue
		}
		words = append(words, p)
	}
	if len(words) == 0 {
		return nil
	}
	var c *Column
	var rest string
	if len(words) > 1 {
		// cells of their own: the name (it may have spaces), then the type
		c = &Column{Name: strings.Trim(strings.TrimLeft(words[0], "+#~- "), "\"`")}
		rest = strings.Join(words[1:], " ")
	} else {
		m := regDrawCol.FindStringSubmatch(words[0])
		if m == nil {
			return nil
		}
		c = &Column{Name: strings.Trim(m[1], "\"`")}
		rest = strings.TrimSpace(m[2])
	}
	c.Name = strings.Join(strings.Fields(c.Name), "_")
	// flags written after the type: PK, FK, NOT NULL, UNIQUE, AUTO_INCREMENT
	rest = regFlags.ReplaceAllStringFunc(rest, func(f string) string {
		marks = append(marks, strings.ToLower(strings.Join(strings.Fields(f), " ")))
		return ""
	})
	c.Type = strings.TrimSpace(strings.Trim(strings.TrimSpace(rest), ","))
	for _, mk := range marks {
		switch {
		case strings.Contains(mk, "pk"), mk == "primary key", mk == "🔑", mk == "#":
			c.PK = true
			if strings.Contains(mk, "fk") {
				e.fk[strings.ToLower(c.Name)] = true
			}
		case mk == "fk", mk == "foreign key":
			e.fk[strings.ToLower(c.Name)] = true
		case mk == "uk", mk == "uq", mk == "unique":
			c.Unique = true
		case mk == "not null", mk == "nn":
			c.NotNull = true
		case mk == "auto_increment", mk == "autoincrement", mk == "identity", mk == "ai", mk == "serial":
			c.Increment = true
		}
	}
	if c.Type == "" {
		if strings.EqualFold(c.Name, "id") || c.PK && e.fk[strings.ToLower(c.Name)] {
			c.Type = "int"
		} else {
			c.Type = "text"
		}
	}
	if e.table.Column(c.Name) != nil {
		return nil
	}
	e.table.Columns = append(e.table.Columns, c)

	return c
}

// card is the crow's-foot end of an arrow style in the notation of Mermaid
func card(arrow string) string {
	switch strings.ToLower(arrow) {
	case "ermany", "erzerotomany":
		return "o{"
	case "eronetomany":
		return "|{"
	case "erzerotoone":
		return "|o"
	}

	return "||"
}

func (d *drawio) edge(c mxCell) {
	src, dst := d.tables[c.Source], d.tables[c.Target]
	if src == nil || dst == nil || src == dst && d.columns[c.Source].column == d.columns[c.Target].column {
		return
	}
	st := style(c.Style)
	sCard, tCard := card(st["startarrow"]), card(st["endarrow"])

	sc, sok := d.columns[c.Source]
	tc, tok := d.columns[c.Target]
	if !sok || !tok {
		// between tables: the key column is found as in Mermaid
		d.p.rels = append(d.p.rels, mermaidRel{left: d.id(src), lCard: sCard, rCard: tCard, right: d.id(dst),
			label: text(c.Value)})
		return
	}

	child, parent := sc, tc
	switch {
	case many(tCard) && !many(sCard):
		child, parent = tc, sc
	case many(sCard):
	case tc.entity.fk[strings.ToLower(tc.column.Name)] && !sc.entity.fk[strings.ToLower(sc.column.Name)]:
		child, parent = tc, sc
	case !parent.column.PK && child.column.PK:
		child, parent = parent, child
	}
	child.entity.used[strings.ToLower(child.column.Name)] = true
	r := &Ref{Table: child.entity.table.Name, Columns: []string{child.column.Name},
		RefTable: parent.entity.table.Name, RefColumns: []string{parent.column.Name}}
	if !child.column.NotNull && !child.column.PK {
		r.OnDelete = "set null"
	}
	d.refs = append(d.refs, r)
}

// id of an entity in the parser
func (d *drawio) id(e *mermaidEntity) string {
	for id, x := range d.p.byID {
		if x == e {
			return id
		}
	}

	return strconv.Quote(e.table.Name)
}
