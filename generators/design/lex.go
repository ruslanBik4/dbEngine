// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package design

import (
	"fmt"
	"strings"
	"unicode"
)

type tokKind int

const (
	tEOF     tokKind = iota
	tIdent           // name, or "quoted name"
	tString          // 'text', '''text''', "text" (Prisma, Mermaid)
	tExpr            // `expression`
	tNumber          // 42, 3.5
	tPunct           // { } [ ] ( ) , : . > < - <> ? @ ...
	tNewline         // end of a line
)

type token struct {
	kind   tokKind
	text   string
	quoted bool // "quoted" identifier
	line   int
	doc    string // /// comments before the token (Prisma)
}

type lexOptions struct {
	hashComments   bool // # comments (D2)
	dashComments   bool // -- comments
	doubleIsString bool // "x" is a string, not a quoted identifier (Prisma)
	docComments    bool // keep /// comments as token.doc (Prisma)
}

// lex splits a design into tokens.
func lex(src string, opt lexOptions) ([]token, error) {
	var (
		toks []token
		line = 1
		doc  []string
		rs   = []rune(src)
	)
	emit := func(t token) {
		t.line = line
		if len(doc) > 0 && t.kind != tNewline {
			t.doc = strings.Join(doc, "\n")
			doc = nil
		}
		toks = append(toks, t)
	}
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case r == '\n':
			emit(token{kind: tNewline})
			line++
			i++
		case unicode.IsSpace(r) || r == ';' && opt.hashComments:
			if r == ';' { // D2 separates statements with ;
				emit(token{kind: tNewline})
			}
			i++
		case r == '/' && i+1 < len(rs) && rs[i+1] == '/':
			j := i
			for j < len(rs) && rs[j] != '\n' {
				j++
			}
			if opt.docComments && i+2 < len(rs) && rs[i+2] == '/' {
				doc = append(doc, strings.TrimSpace(string(rs[i+3:j])))
			}
			i = j
		case r == '#' && opt.hashComments, r == '-' && opt.dashComments && i+1 < len(rs) && rs[i+1] == '-':
			for i < len(rs) && rs[i] != '\n' {
				i++
			}
		case r == '/' && i+1 < len(rs) && rs[i+1] == '*':
			j := i + 2
			for j+1 < len(rs) && !(rs[j] == '*' && rs[j+1] == '/') {
				if rs[j] == '\n' {
					line++
				}
				j++
			}
			if j+1 >= len(rs) {
				return nil, fmt.Errorf("line %d: unclosed /* comment", line)
			}
			i = j + 2
		case r == '\'' && i+2 < len(rs) && rs[i+1] == '\'' && rs[i+2] == '\'':
			end := strings.Index(string(rs[i+3:]), "'''")
			if end < 0 {
				return nil, fmt.Errorf("line %d: unclosed ''' string", line)
			}
			text := string(rs[i+3:])[:end]
			emit(token{kind: tString, text: dedent(text)})
			line += strings.Count(text, "\n")
			i += 3 + len([]rune(text)) + 3
		case r == '\'' || r == '"' || r == '`':
			j := i + 1
			var b strings.Builder
			for ; j < len(rs) && rs[j] != r; j++ {
				if rs[j] == '\\' && j+1 < len(rs) && r != '`' {
					j++
					switch rs[j] {
					case 'n':
						b.WriteRune('\n')
						continue
					case 't':
						b.WriteRune('\t')
						continue
					}
				}
				if rs[j] == '\n' {
					line++
				}
				b.WriteRune(rs[j])
			}
			if j >= len(rs) {
				return nil, fmt.Errorf("line %d: unclosed %c", line, r)
			}
			t := token{kind: tString, text: b.String()}
			switch {
			case r == '`':
				t.kind = tExpr
			case r == '"' && !opt.doubleIsString:
				t.kind, t.quoted = tIdent, true
			}
			emit(t)
			i = j + 1
		case unicode.IsDigit(r) || r == '.' && i+1 < len(rs) && unicode.IsDigit(rs[i+1]) && !isWord(prev(rs, i)):
			j := i
			for j < len(rs) && (unicode.IsDigit(rs[j]) || rs[j] == '.' && j+1 < len(rs) && unicode.IsDigit(rs[j+1])) {
				j++
			}
			if j < len(rs) && isWord(rs[j]) { // 3d_models: a name
				for j < len(rs) && isWord(rs[j]) {
					j++
				}
				emit(token{kind: tIdent, text: string(rs[i:j])})
			} else {
				emit(token{kind: tNumber, text: string(rs[i:j])})
			}
			i = j
		case isWord(r):
			j := i
			for j < len(rs) && isWord(rs[j]) {
				j++
			}
			emit(token{kind: tIdent, text: string(rs[i:j])})
			i = j
		case r == '<' && i+1 < len(rs) && (rs[i+1] == '>' || rs[i+1] == '-'),
			r == '-' && i+1 < len(rs) && rs[i+1] == '>',
			r == '@' && i+1 < len(rs) && rs[i+1] == '@':
			emit(token{kind: tPunct, text: string(rs[i : i+2])})
			i += 2
		default:
			emit(token{kind: tPunct, text: string(r)})
			i++
		}
	}
	emit(token{kind: tNewline})
	emit(token{kind: tEOF})

	return toks, nil
}

func isWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func prev(rs []rune, i int) rune {
	if i == 0 {
		return ' '
	}
	return rs[i-1]
}

// dedent removes the common indent of a multi-line string.
func dedent(s string) string {
	lines := strings.Split(strings.Trim(s, "\n"), "\n")
	indent := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, " \t"))
		if indent < 0 || n < indent {
			indent = n
		}
	}
	for i, l := range lines {
		if len(l) >= indent && indent > 0 {
			lines[i] = l[indent:]
		}
	}

	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// parser walks the tokens.
type parser struct {
	toks []token
	pos  int
}

func (p *parser) peek() token { return p.toks[p.pos] }

func (p *parser) peekAt(n int) token {
	if p.pos+n < len(p.toks) {
		return p.toks[p.pos+n]
	}
	return p.toks[len(p.toks)-1]
}

func (p *parser) next() token {
	t := p.toks[p.pos]
	if t.kind != tEOF {
		p.pos++
	}
	return t
}

// is reports the next token is the punctuation or the keyword (case-insensitively).
func (p *parser) is(text string) bool {
	t := p.peek()
	return (t.kind == tPunct || t.kind == tIdent && !t.quoted) && strings.EqualFold(t.text, text)
}

func (p *parser) accept(text string) bool {
	if p.is(text) {
		p.next()
		return true
	}
	return false
}

func (p *parser) expect(text string) error {
	if !p.accept(text) {
		return p.errorf("expected %q, found %q", text, p.peek().text)
	}
	return nil
}

func (p *parser) skipNewlines() {
	for p.peek().kind == tNewline {
		p.next()
	}
}

func (p *parser) skipLine() {
	for p.peek().kind != tNewline && p.peek().kind != tEOF {
		p.next()
	}
}

// skipToEnd skips to the end of the line or to the closing brace of a one-line block.
func (p *parser) skipToEnd() {
	for t := p.peek(); t.kind != tNewline && t.kind != tEOF && !(t.kind == tPunct && t.text == "}"); t = p.peek() {
		p.next()
	}
}

// skipBlock skips to the brace that closes the one just read.
func (p *parser) skipBlock() error {
	depth := 1
	for depth > 0 {
		t := p.next()
		switch {
		case t.kind == tEOF:
			return p.errorf("unclosed {")
		case t.kind == tPunct && t.text == "{":
			depth++
		case t.kind == tPunct && t.text == "}":
			depth--
		}
	}
	return nil
}

func (p *parser) errorf(format string, args ...any) error {
	return fmt.Errorf("line %d: "+format, append([]any{p.peek().line}, args...)...)
}

// name reads a name: ident or "quoted".
func (p *parser) name() (string, error) {
	t := p.peek()
	if t.kind != tIdent && t.kind != tString {
		return "", p.errorf("expected a name, found %q", t.text)
	}
	p.next()
	return t.text, nil
}

// qualified reads schema.name and returns the name without the schema.
func (p *parser) qualified() (string, error) {
	name, err := p.name()
	if err != nil {
		return "", err
	}
	for p.is(".") && (p.peekAt(1).kind == tIdent || p.peekAt(1).kind == tString) {
		p.next()
		name, _ = p.name()
	}
	return name, nil
}
