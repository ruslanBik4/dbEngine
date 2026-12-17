// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package proto generates a Protocol Buffers API with a Go server from a
// database schema: one .proto file per table with a row message and a service
// (Get, List, Create, Update, Upsert, Delete as the table allows), the buf
// setup that compiles them, and a Go server that implements the services over
// database/sql with the SQL of the database.
//
// The output is a Go module:
//
//	buf.yaml, buf.gen.yaml   buf module in proto/, code into gen/
//	Makefile                 make tools, make generate, make lint, make run
//	go.mod, README.md
//	proto/<package path>/<table>.proto
//	server/dbengine.go       generic operations, type conversions, errors
//	server/<table>.go        <Table>Server: the service of a table
//	server/server.go         Register: all services at once
//	cmd/server/main.go       opens the database and serves
//
// Transport selects the server side: "grpc" (default, google.golang.org/grpc)
// or "connect" (connectrpc.com/connect: gRPC, gRPC-Web and HTTP/JSON from one
// net/http handler).
//
// The .proto files and the Go files under server/ are generated and always
// written; generated server files of dropped tables are removed, files of the
// user in server/ are kept. The other files are written only when they are
// missing, so they can be edited.
//
// Field numbers of the row messages stay stable: when proto/ already holds a
// file of the table, its numbers are kept, new columns get new numbers and the
// numbers and names of dropped columns become reserved.
package proto

import (
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// Transports of the generated server.
const (
	GRPC    = "grpc"
	Connect = "connect"
)

// Options of the generator.
type Options struct {
	Dst       string // output directory: the Go module
	Package   string // protobuf package, "db.v1" by default; ".v1" is added when it has no version
	Module    string // Go module path, "example.com/<database>" by default
	Transport string // GRPC (default) or Connect
}

var (
	regPackage = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)
	regVersion = regexp.MustCompile(`^v\d+((alpha|beta)\d*)?$`)
	regModule  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~-]*(/[A-Za-z0-9._~-]+)*$`)
)

// ErrTransport is returned for an unknown transport.
var ErrTransport = errors.New(`proto: transport must be "grpc" or "connect"`)

// Normalize checks the options and fills the defaults; database names the default module.
func (opt *Options) Normalize(database string) error {
	opt.Transport = strings.ToLower(strings.TrimSpace(opt.Transport))
	switch opt.Transport {
	case "", GRPC, "grpc-go":
		opt.Transport = GRPC
	case Connect, "connect-go", "connectrpc":
		opt.Transport = Connect
	default:
		return ErrTransport
	}

	opt.Package = strings.ToLower(strings.TrimSpace(opt.Package))
	if opt.Package == "" {
		opt.Package = "db.v1"
	}
	if !regPackage.MatchString(opt.Package) {
		return fmt.Errorf("proto: package %q must be dot separated lower case names, such as shop.v1", opt.Package)
	}
	if parts := strings.Split(opt.Package, "."); !regVersion.MatchString(parts[len(parts)-1]) {
		opt.Package += ".v1"
	}

	opt.Module = strings.TrimSpace(opt.Module)
	if opt.Module == "" {
		name := schema.Snake(database)
		if name == "" || strings.HasPrefix(name, "f_") {
			name = "db"
		}
		opt.Module = "example.com/" + name
	}
	if !regModule.MatchString(opt.Module) {
		return fmt.Errorf("proto: module %q is not a Go module path", opt.Module)
	}

	return nil
}

// Generate writes the module for s into opt.Dst.
func Generate(s *schema.Schema, opt Options) error {
	switch s.Driver {
	case schema.Postgres, schema.MySQL, schema.SQLite, schema.Oracle:
	default:
		return fmt.Errorf("proto: unknown database %q", s.Driver)
	}
	if err := opt.Normalize(s.Database); err != nil {
		return err
	}

	m := newModel(s, opt)
	protoDir := filepath.Join(opt.Dst, "proto", filepath.FromSlash(m.PkgPath))
	for i := range m.Tables {
		t := &m.Tables[i]
		old, err := readNumbers(filepath.Join(protoDir, t.File+".proto"), t.Message)
		if err != nil {
			return err
		}
		t.number(old)
	}

	files := map[string]string{}
	for _, t := range m.Tables {
		files[filepath.Join("proto", m.PkgPath, t.File+".proto")] = m.protoFile(t)
		files[filepath.Join("server", t.File+".go")] = m.goTable(t)
	}
	files[filepath.Join("server", "dbengine.go")] = m.goRuntime()
	files[filepath.Join("server", "server.go")] = m.goRegister()

	scaffold := map[string]string{
		"go.mod":       m.render(tplGoMod),
		"buf.yaml":     m.render(tplBuf),
		"buf.gen.yaml": m.render(tplBufGen),
		"Makefile":     m.render(tplMakefile),
		"README.md":    m.render(tplReadme),
		filepath.Join("cmd", "server", "main.go"): m.goMain(),
	}

	if err := removeGenerated(filepath.Join(opt.Dst, "server")); err != nil {
		return err
	}
	for name, content := range files {
		if err := write(opt.Dst, name, content); err != nil {
			return err
		}
	}
	for name, content := range scaffold {
		if _, err := os.Stat(filepath.Join(opt.Dst, name)); err == nil {
			continue
		}
		if err := write(opt.Dst, name, content); err != nil {
			return err
		}
	}

	return nil
}

// removeGenerated deletes the Go files an earlier run wrote into dir (of
// dropped tables too) and keeps the files of the user.
func removeGenerated(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasPrefix(string(b), goHeader) {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
	}

	return nil
}

func write(dst, name, content string) error {
	path := filepath.Join(dst, name)
	if strings.HasSuffix(name, ".go") {
		b, err := format.Source([]byte(content))
		if err != nil {
			return fmt.Errorf("proto: format %s: %w\n%s", name, err, content)
		}
		content = string(b)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	return os.WriteFile(path, []byte(content), 0o644)
}

// model is the data of all files.
type model struct {
	Driver    string
	Database  string
	Package   string // protobuf package: shop.v1
	PkgPath   string // shop/v1
	GoPkg     string // package name of the generated stubs: shopv1
	GoImport  string // import path of the stubs: example.com/shop/gen/shop/v1
	Module    string
	Transport string
	Arrays    bool // some column is a PostgreSQL array
	Tables    []table
}

func newModel(s *schema.Schema, opt Options) *model {
	parts := strings.Split(opt.Package, ".")
	m := &model{
		Driver:    s.Driver,
		Database:  s.Database,
		Package:   opt.Package,
		PkgPath:   strings.Join(parts, "/"),
		Module:    opt.Module,
		Transport: opt.Transport,
	}
	m.GoPkg = strings.ReplaceAll(strings.Join(parts[max(0, len(parts)-2):], ""), "_", "")
	m.GoImport = m.Module + "/gen/" + m.PkgPath

	messages := map[string]bool{}
	files := map[string]bool{}
	for _, t := range s.Tables {
		tb := newTable(s, t)
		for messages[tb.Message] {
			tb.Message += "X"
		}
		messages[tb.Message] = true
		for files[tb.File] {
			tb.File += "_"
		}
		files[tb.File] = true
		tb.Var = lowerFirst(goCamel(tb.Message)) + "Table"
		tb.GoName = goCamel(tb.Message)
		for _, f := range tb.Fields {
			if f.Repeated {
				m.Arrays = true
			}
		}
		m.Tables = append(m.Tables, tb)
	}

	return m
}

// table is one table with its message and service.
type table struct {
	schema.Table
	Message string // row message: Users
	GoName  string // Go name of the message
	Service string // UsersService
	File    string // users
	Var     string // usersTable
	Fields  []*field
	Key     []*field // primary key fields of the row message
	Auto    *field
	// Reserved numbers and names of the row message (dropped columns).
	Reserved      []int
	ReservedNames []string
}

// Operations of the service.
func (t table) HasGet() bool    { return len(t.Key) > 0 }
func (t table) HasCreate() bool { return !t.View }
func (t table) HasUpdate() bool { return t.CanUpdate() }
func (t table) HasUpsert() bool { return t.CanUpsert() }
func (t table) HasDelete() bool { return !t.View && len(t.Key) > 0 }

var messageSuffixes = []string{"Request", "Response", "Service"}

func newTable(s *schema.Schema, t schema.Table) table {
	res := table{Table: t, Message: schema.Pascal(t.Name), File: fileName(t.Name)}
	for _, suffix := range messageSuffixes {
		if strings.HasSuffix(res.Message, suffix) {
			res.Message += "Row"
			break
		}
	}
	res.Service = res.Message + "Service"

	// field names must differ, and so must their JSON and Go names
	taken := map[string]bool{}
	free := func(name string) bool {
		return !taken["p:"+name] && !taken["j:"+jsonName(name)] && !taken["g:"+goCamel(name)] && !goReserved[goCamel(name)]
	}
	for _, c := range t.Columns {
		res.Fields = append(res.Fields, newField(s.Driver, c))
	}
	// a field whose Go name is the getter of another one ("get_name" and "name") is renamed too
	for _, f := range res.Fields {
		taken["getter:"+goCamel(f.Name)] = true
	}
	for _, f := range res.Fields {
		base := f.Name
		for n := 2; !free(f.Name) || (strings.HasPrefix(goCamel(f.Name), "Get") && taken["getter:"+strings.TrimPrefix(goCamel(f.Name), "Get")]); n++ {
			f.Name = base + "_" + strconv.Itoa(n)
		}
		taken["p:"+f.Name], taken["j:"+jsonName(f.Name)], taken["g:"+goCamel(f.Name)] = true, true, true
	}
	for _, f := range res.Fields {
		f.GoName = goCamel(f.Name)
		if f.Column.Primary {
			res.Key = append(res.Key, f)
		}
		if f.Column.Primary && f.Column.AutoIncrement {
			res.Auto = f
		}
	}
	if t.View {
		res.Key, res.Auto = nil, nil
	}

	return res
}

// fileName is the base name of the files of a table; Go would read a name
// ending in _test as a test and one ending in _<os> or _<arch> as a build constraint.
func fileName(table string) string {
	name := schema.Snake(table)
	parts := strings.Split(name, "_")
	if last := parts[len(parts)-1]; len(parts) > 1 && (last == "test" || goOSArch[last]) {
		name += "_table"
	}

	return name
}

var goOSArch = map[string]bool{
	"aix": true, "android": true, "darwin": true, "dragonfly": true, "freebsd": true, "hurd": true, "illumos": true,
	"ios": true, "js": true, "linux": true, "nacl": true, "netbsd": true, "openbsd": true, "plan9": true,
	"solaris": true, "wasip1": true, "windows": true, "zos": true, "unix": true,
	"386": true, "amd64": true, "amd64p32": true, "arm": true, "armbe": true, "arm64": true, "arm64be": true,
	"loong64": true, "mips": true, "mipsle": true, "mips64": true, "mips64le": true, "mips64p32": true,
	"mips64p32le": true, "ppc": true, "ppc64": true, "ppc64le": true, "riscv": true, "riscv64": true,
	"s390": true, "s390x": true, "sparc": true, "sparc64": true, "wasm": true,
}

// goReserved are the Go names of the methods of messages: protoc-gen-go renames fields with them.
var goReserved = map[string]bool{
	"Reset": true, "String": true, "ProtoMessage": true, "Marshal": true, "Unmarshal": true,
	"ExtensionRangeArray": true, "ExtensionMap": true, "Descriptor": true, "ProtoReflect": true,
}

// field is a column as a field of the row message.
type field struct {
	Column   schema.Column
	Name     string // proto field name
	GoName   string // Go field name in the generated struct
	Number   int
	Type     string // proto type of an element: int64, string, google.protobuf.Timestamp ...
	Kind     string // conversion: bool, int32, uint32, int64, uint64, float, double, string, decimal, date, time, uuid, bytes, timestamp, json
	Repeated bool   // PostgreSQL array
	Optional bool   // proto3 optional scalar: *T in Go
	Message  bool   // message type: *T in Go, nil is NULL
}

// Presence reports whether the Go value can tell an unset field.
func (f *field) Presence() bool { return f.Optional || f.Message || (f.Kind == "bytes" && !f.Repeated) }

func newField(driver string, c schema.Column) *field {
	f := &field{Column: c, Name: schema.Snake(c.Name)}
	f.Type, f.Kind = protoType(c)
	f.Repeated = c.Array && driver == schema.Postgres && c.Cast == ""
	f.Message = strings.HasPrefix(f.Type, "google.")
	// a NULL, a database default or a generated key needs presence
	f.Optional = !f.Repeated && !f.Message && f.Kind != "bytes" && (c.Nullable || c.AutoIncrement || c.HasDefault)

	return f
}

// protoType maps the logical type of a column.
func protoType(c schema.Column) (typ, kind string) {
	if c.Cast != "" {
		return "string", "string"
	}
	switch c.Type {
	case schema.Bool:
		return "bool", "bool"
	case schema.Int16, schema.Int32:
		if c.Unsigned {
			return "uint32", "uint32"
		}
		return "int32", "int32"
	case schema.Int64:
		if c.Unsigned {
			return "uint64", "uint64"
		}
		return "int64", "int64"
	case schema.Float32:
		return "float", "float"
	case schema.Float64:
		return "double", "double"
	case schema.Decimal:
		return "string", "decimal"
	case schema.Bytes:
		return "bytes", "bytes"
	case schema.Date:
		return "string", "date"
	case schema.Time:
		return "string", "time"
	case schema.Timestamp, schema.TimestampTZ:
		return "google.protobuf.Timestamp", "timestamp"
	case schema.JSON:
		return "google.protobuf.Value", "json"
	case schema.UUID:
		return "string", "uuid"
	default:
		return "string", "string"
	}
}

// number sets the field numbers of the row message: kept from old, new ones
// after the highest used number, dropped fields reserved.
func (t *table) number(old *numbers) {
	if old == nil {
		for i, f := range t.Fields {
			f.Number = i + 1
		}
		return
	}

	used := map[int]bool{}
	next := 1
	for _, n := range old.Reserved {
		used[n] = true
		next = max(next, n+1)
	}
	for _, n := range old.Fields {
		used[n] = true
		next = max(next, n+1)
	}
	kept := map[string]bool{}
	for _, f := range t.Fields {
		if n, ok := old.Fields[f.Name]; ok {
			f.Number = n
			kept[f.Name] = true
		}
	}
	for _, f := range t.Fields {
		if f.Number == 0 {
			for used[next] || (next >= 19000 && next <= 19999) {
				next++
			}
			f.Number = next
			used[next] = true
		}
	}

	t.Reserved = append(t.Reserved, old.Reserved...)
	t.ReservedNames = append(t.ReservedNames, old.ReservedNames...)
	for name, n := range old.Fields {
		if !kept[name] {
			t.Reserved = append(t.Reserved, n)
			t.ReservedNames = append(t.ReservedNames, name)
		}
	}
	sort.Ints(t.Reserved)
	sort.Strings(t.ReservedNames)
	// a reserved name may come back as a column
	names := t.ReservedNames[:0]
	for _, name := range t.ReservedNames {
		if !kept[name] && !t.hasField(name) {
			names = append(names, name)
		}
	}
	t.ReservedNames = names
}

func (t *table) hasField(name string) bool {
	for _, f := range t.Fields {
		if f.Name == name {
			return true
		}
	}

	return false
}

// goCamel is the name protoc-gen-go gives a field or message (protogen GoCamelCase).
func goCamel(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '.' && i+1 < len(s) && isLower(s[i+1]):
		case c == '.':
			b = append(b, '_')
		case c == '_' && (i == 0 || s[i-1] == '.'):
			b = append(b, 'X')
		case c == '_' && i+1 < len(s) && isLower(s[i+1]):
		case c >= '0' && c <= '9':
			b = append(b, c)
		default:
			if isLower(c) {
				c -= 'a' - 'A'
			}
			b = append(b, c)
			for ; i+1 < len(s) && isLower(s[i+1]); i++ {
				b = append(b, s[i+1])
			}
		}
	}

	return string(b)
}

// jsonName is the default JSON name protoc gives a field: lowerCamelCase.
func jsonName(s string) string {
	var b strings.Builder
	upper := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '_':
			upper = true
		case upper && isLower(c):
			b.WriteByte(c - ('a' - 'A'))
			upper = false
		default:
			b.WriteByte(c)
			upper = false
		}
	}

	return b.String()
}

func isLower(c byte) bool { return c >= 'a' && c <= 'z' }

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := strings.ToLower(s[:1]) + s[1:]
	if goKeywords[r] {
		r += "_"
	}

	return r
}

var goKeywords = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true, "default": true,
	"defer": true, "else": true, "fallthrough": true, "for": true, "func": true, "go": true, "goto": true,
	"if": true, "import": true, "interface": true, "map": true, "package": true, "range": true,
	"return": true, "select": true, "struct": true, "switch": true, "type": true, "var": true,
}
