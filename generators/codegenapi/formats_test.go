// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package codegenapi

import (
	"strings"
	"testing"
)

// TestNewFormats: draw.io, PlantUML and OpenAPI designs, by name (with aliases) and found from the text
func TestNewFormats(t *testing.T) {
	puml := "@startuml\nentity item {\n  *id : int\n  --\n  title : text\n}\n@enduml"
	oas := "openapi: 3.0.0\ncomponents:\n  schemas:\n    Item:\n      type: object\n      properties:\n        id: {type: integer}\n        title: {type: string}\n"
	drawio := `<mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/>` +
		`<mxCell id="t" value="items" style="swimlane;" vertex="1" parent="1"><mxGeometry/></mxCell>` +
		`<mxCell id="t1" value="id int PK&lt;br&gt;title text" style="text;html=1;" vertex="1" parent="t"><mxGeometry y="26"/></mxCell>` +
		`</root></mxGraphModel>`
	for _, c := range []struct{ format, design, want string }{
		{"", puml, "plantuml"}, {"puml", puml, "plantuml"},
		{"", oas, "openapi"}, {"swagger", oas, "openapi"},
		{"", drawio, "drawio"}, {"draw.io", drawio, "drawio"},
	} {
		req := &Request{Design: c.design, Format: c.format}
		s, err := Limits{}.Parse(req, false)
		if err != nil {
			t.Errorf("%s/%s: %v", c.want, c.format, err)
			continue
		}
		if req.Format != c.want || len(s.Tables) != 1 || !strings.Contains(req.DDL, "CREATE TABLE") {
			t.Errorf("%s/%s: format %q, %d tables:\n%s", c.want, c.format, req.Format, len(s.Tables), req.DDL)
		}
	}
	if _, err := (Limits{}).Parse(&Request{Design: puml, Format: "xml"}, false); !IsBadRequest(err) ||
		!strings.Contains(err.Error(), "openapi") {
		t.Errorf("unknown format: %v", err)
	}
}
