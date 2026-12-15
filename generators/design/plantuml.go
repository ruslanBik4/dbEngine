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

// ParsePlantUML reads a PlantUML IE (entity-relationship) diagram
// (https://plantuml.com/ie-diagram):
//
//	@startuml
//	entity "Customer" as customer {
//	  *id : int <<generated>>
//	  --
//	  *email : varchar(120) <<unique>>
//	  name : text
//	}
//	entity order {
//	  *id : bigint
//	  --
//	  *customer_id : int <<FK>>
//	}
//	customer ||--o{ order
//	@enduml
//
// Entities are entity, class or table (also the table(name) macro); fields
// are "name : type" or "name type". The fields above the first separator
// (--, ==, .., __) are the primary key unless a field says <<PK>>; "*" makes
// a field NOT NULL; <<PK>>, <<FK>>, <<unique>>, <<generated>> (or
// <<auto_increment>>) and the macros primary_key(x), foreign_key(x),
// unique(x), not_null(x), column(x) mark them. Relationships use the
// crow's-foot ends of Mermaid (|o, ||, }o, }|, o{, |{) and get their foreign
// keys by the rules of ParseMermaid; a plain a --> b means a references b.
func ParsePlantUML(src string) (*Model, error) {
	p := &mermaidParser{m: &Model{}, byID: map[string]*mermaidEntity{}}
	if err := parsePlantUML(p, src); err != nil {
		return nil, err
	}

	return p.m, p.finish()
}

var (
	regPumlName   = `("[^"]+"|[\p{L}\p{N}_.$]+)`
	regPumlEntity = regexp.MustCompile(`(?i)^(?:entity|class|table|object)\s+` + regPumlName +
		`(?:\s+as\s+` + regPumlName + `)?(?:\s*<<[^>]*>>)*(?:\s*#[\w#]+)?\s*(\{)?\s*(\})?$`)
	regPumlMacroEntity = regexp.MustCompile(`(?i)^table\(\s*` + regPumlName + `\s*(?:,\s*` + regPumlName + `\s*)?\)\s*(\{)?\s*(\})?$`)
	regPumlEnd         = `([|}][|o]|[|o][|{]|o[|{]|[|}]o)`
	regPumlRel         = regexp.MustCompile(`^` + regPumlName + `\s*` + regPumlEnd + `?((?:-+|\.+)(?:(?:up|down|left|right|u|d|l|r)(?:-+|\.+))?)` +
		regPumlEnd + `?(>)?\s*` + regPumlName + `\s*(?::\s*(.*))?$`)
	regPumlSeparator  = regexp.MustCompile(`^(--+|==+|\.\.+|__+)(.*?(--+|==+|\.\.+|__+))?$`)
	regPumlStereotype = regexp.MustCompile(`<<\s*([^>]*?)\s*>>`)
	regPumlMacroField = regexp.MustCompile(`(?i)^(primary_key|foreign_key|unique|not_null|column)\(\s*([^)]+?)\s*\)\s*(.*)$`)
	regNotNullWords   = regexp.MustCompile(`(?i)\s*\bnot\s+null\b`)
	regPumlField      = regexp.MustCompile(`^(\*)?\s*[+#~-]?\s*("[^"]+"|[\p{L}\p{N}_$]+)\s*(?::\s*|\s+)?(.*)$`)
)

// plantEntity is what the fields of an entity say until it is closed
type plantEntity struct {
	e        *mermaidEntity
	aboveSep []*Column // fields before the first separator
	sep      bool
	marked   bool // a field said PK: the separator rule is off
}

func parsePlantUML(p *mermaidParser, src string) error {
	lines := strings.Split(src, "\n")
	var (
		current *plantEntity
		inNote  bool
		inBlock bool // a /' ... '/ comment
		depth   int  // braces of packages, namespaces...
		found   bool
	)
	for n := 0; n < len(lines); n++ {
		line := strings.TrimSpace(lines[n])
		if inBlock {
			if i := strings.Index(line, "'/"); i >= 0 {
				inBlock, line = false, strings.TrimSpace(line[i+2:])
			} else {
				continue
			}
		}
		if i := strings.Index(line, "/'"); i >= 0 {
			if j := strings.Index(line[i:], "'/"); j >= 0 {
				line = strings.TrimSpace(line[:i] + line[i+j+2:])
			} else {
				inBlock, line = true, strings.TrimSpace(line[:i])
			}
		}
		if strings.HasPrefix(line, "'") || line == "" {
			continue
		}
		low := strings.ToLower(line)
		if inNote {
			if strings.HasPrefix(low, "end note") || strings.HasPrefix(low, "endnote") {
				inNote = false
			}
			continue
		}

		if current != nil {
			body, closed := strings.CutSuffix(line, "}")
			if body = strings.TrimSpace(body); body != "" {
				if err := plantField(p, current, body, n+1); err != nil {
					return err
				}
			}
			if closed {
				current.close()
				current = nil
			}
			continue
		}

		switch {
		case strings.HasPrefix(low, "@startuml"), strings.HasPrefix(low, "@enduml"), strings.HasPrefix(low, "!"),
			strings.HasPrefix(low, "skinparam"), strings.HasPrefix(low, "hide "), strings.HasPrefix(low, "show "),
			strings.HasPrefix(low, "title "), strings.HasPrefix(low, "left to right"), strings.HasPrefix(low, "top to bottom"),
			strings.HasPrefix(low, "caption "), strings.HasPrefix(low, "legend"), strings.HasPrefix(low, "endlegend"),
			strings.HasPrefix(low, "header"), strings.HasPrefix(low, "footer"), strings.HasPrefix(low, "scale "),
			strings.HasPrefix(low, "end ") || low == "end":
			continue
		case strings.HasPrefix(low, "note "):
			// note "x" as n1, note left of a : x - one line; note as n1, note left of a - a block to end note
			if !strings.Contains(line, ":") && !strings.HasPrefix(low, `note "`) {
				inNote = true
			}
			continue
		case regexp.MustCompile(`(?i)^(package|namespace|rectangle|frame|folder|node|together)\b.*\{$`).MatchString(line):
			depth++
			continue
		case line == "}":
			if depth == 0 {
				return fmt.Errorf("line %d: } without {", n+1)
			}
			depth--
			continue
		}

		if m := regPumlRel.FindStringSubmatch(line); m != nil {
			lCard, rCard := m[2], m[4]
			if lCard == "" && rCard == "" {
				if m[5] == "" {
					return fmt.Errorf("line %d: a relationship needs crow's-foot ends (||--o{) or an arrow (-->): %q", n+1, line)
				}
				// a --> b: a holds the key to b
				lCard, rCard = "}o", "||"
			}
			if lCard == "" {
				lCard = "||"
			}
			if rCard == "" {
				rCard = "||"
			}
			p.entity(m[1])
			p.entity(m[6])
			p.rels = append(p.rels, mermaidRel{left: unquote(m[1]), lCard: lCard, rCard: rCard,
				right: unquote(m[6]), label: unquote(strings.TrimSpace(m[7])), line: n + 1})
			continue
		}

		m := regPumlEntity.FindStringSubmatch(line)
		if m == nil {
			m = regPumlMacroEntity.FindStringSubmatch(line)
		}
		if m != nil {
			found = true
			name, alias := unquote(m[1]), unquote(m[2])
			id := name
			if alias != "" {
				id = alias
			}
			e := p.entity(id)
			e.table.Name = schema.Snake(strings.NewReplacer("-", "_", " ", "_", ".", "_").Replace(name))
			if m[3] != "" && m[4] == "" {
				current = &plantEntity{e: e}
			}
			continue
		}

		return fmt.Errorf("line %d: cannot read %q", n+1, line)
	}
	if current != nil {
		return fmt.Errorf("entity %s: unclosed {", current.e.table.Name)
	}
	if !found {
		return fmt.Errorf("no entity found: declare them as entity name { ... }")
	}

	return nil
}

// close: without a field marked PK, the fields above the separator are the key
func (pe *plantEntity) close() {
	if pe.marked || !pe.sep {
		return
	}
	for _, c := range pe.aboveSep {
		c.PK = true
	}
}

func plantField(_ *mermaidParser, pe *plantEntity, line string, n int) error {
	if regPumlSeparator.MatchString(line) {
		pe.sep = true
		return nil
	}

	var stereo []string
	line = regPumlStereotype.ReplaceAllStringFunc(line, func(s string) string {
		stereo = append(stereo, strings.ToLower(regPumlStereotype.FindStringSubmatch(s)[1]))
		return ""
	})
	line = strings.TrimSpace(line)
	if strings.HasSuffix(line, "{PK}") {
		stereo, line = append(stereo, "pk"), strings.TrimSpace(strings.TrimSuffix(line, "{PK}"))
	}

	star := false
	if rest, ok := strings.CutPrefix(line, "*"); ok {
		star, line = true, strings.TrimSpace(rest)
	}
	if m := regPumlMacroField.FindStringSubmatch(line); m != nil {
		stereo = append(stereo, strings.ToLower(m[1]))
		line = m[2] + " " + strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m[3]), ":"))
	}
	m := regPumlField.FindStringSubmatch(line)
	if m == nil || m[2] == "" {
		return fmt.Errorf("line %d: cannot read field %q: write it as: name : type", n, line)
	}
	c := &Column{Name: unquote(m[2]), Type: strings.TrimSpace(m[3]), NotNull: star || m[1] != ""}
	c.Type = strings.TrimSpace(strings.TrimSuffix(c.Type, ";"))
	if loc := regNotNullWords.FindStringIndex(c.Type); loc != nil {
		c.NotNull, c.Type = true, strings.TrimSpace(c.Type[:loc[0]]+c.Type[loc[1]:])
	}
	if c.Type == "" {
		c.Type = "text"
	}
	for _, s := range stereo {
		switch strings.ReplaceAll(strings.ReplaceAll(s, " ", "_"), "-", "_") {
		case "pk", "primary_key", "id":
			c.PK, pe.marked = true, true
		case "fk", "foreign_key":
			pe.e.fk[strings.ToLower(c.Name)] = true
		case "unique", "uk", "uq":
			c.Unique = true
		case "not_null", "nn", "mandatory":
			c.NotNull = true
		case "generated", "auto_increment", "autoincrement", "serial", "identity", "ai":
			c.Increment = true
		}
	}
	pe.e.table.Columns = append(pe.e.table.Columns, c)
	if !pe.sep {
		pe.aboveSep = append(pe.aboveSep, c)
	}

	return nil
}
