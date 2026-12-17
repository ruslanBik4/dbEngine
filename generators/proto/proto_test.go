// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package proto

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ruslanBik4/dbEngine/generators/schema"
	"github.com/ruslanBik4/dbEngine/generators/schema/schematest"
)

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	require.NoError(t, err)

	return string(b)
}

var regRPC = regexp.MustCompile(`rpc (\w+)\(`)

func rpcs(proto string) []string {
	var res []string
	for _, m := range regRPC.FindAllStringSubmatch(proto, -1) {
		res = append(res, m[1])
	}

	return res
}

func TestGenerate(t *testing.T) {
	params := map[string]string{schema.Postgres: "$1", schema.MySQL: "?", schema.SQLite: "?", schema.Oracle: ":1"}
	for _, driver := range []string{schema.Postgres, schema.MySQL, schema.SQLite, schema.Oracle} {
		for _, transport := range []string{"", Connect} {
			dir := t.TempDir()
			require.NoError(t, Generate(schematest.Sample(driver), Options{Dst: dir, Package: "shop", Transport: transport}), driver)

			users := read(t, dir, "proto/shop/v1/users.proto")
			assert.Contains(t, users, "package shop.v1;")
			assert.Contains(t, users, `option go_package = "example.com/shop/gen/shop/v1;shopv1";`)
			assert.Contains(t, users, "optional int64 id = 1;")               // generated key
			assert.Contains(t, users, "string name = 2;")                     // NOT NULL
			assert.Contains(t, users, "google.protobuf.Timestamp created_at") // timestamp
			assert.Contains(t, users, "bytes avatar = 6;")
			assert.Equal(t, []string{"GetUsers", "ListUsers", "CreateUsers", "UpdateUsers", "UpsertUsers", "DeleteUsers"}, rpcs(users))
			assert.Contains(t, users, "google.protobuf.FieldMask update_mask = 2;")

			assert.Equal(t, []string{"ListActiveUsers"}, rpcs(read(t, dir, "proto/shop/v1/active_users.proto")), "view")
			assert.Equal(t, []string{"ListLog", "CreateLog"}, rpcs(read(t, dir, "proto/shop/v1/log.proto")), "no key")
			pair := read(t, dir, "proto/shop/v1/pair.proto")
			assert.Contains(t, pair, "message DeletePairRequest {\n  // a of the primary key.\n  int32 a = 1;\n  // b of the primary key.\n  string b = 2;\n}")

			code := read(t, dir, "server/users.go")
			assert.Contains(t, code, "func NewUsersServer(db *sql.DB) *UsersServer")
			assert.Contains(t, code, "WHERE id = "+params[driver])
			assert.Contains(t, code, `pb "example.com/shop/gen/shop/v1"`)
			runtime := read(t, dir, "server/dbengine.go")
			reg := read(t, dir, "server/server.go")
			main := read(t, dir, "cmd/server/main.go")
			gen := read(t, dir, "buf.gen.yaml")
			if transport == Connect {
				assert.Contains(t, code, "func (h usersHandler) GetUsers(ctx context.Context, req *connect.Request[pb.GetUsersRequest])")
				assert.NotContains(t, code, "Unimplemented")
				assert.Contains(t, runtime, "connect.NewError(connect.Code(c)")
				assert.Contains(t, reg, "mux.Handle(shopv1connect.NewUsersServiceHandler(usersHandler{NewUsersServer(db)}, opts...))")
				assert.Contains(t, main, "SetUnencryptedHTTP2(true)")
				assert.Contains(t, gen, "protoc-gen-connect-go")
			} else {
				assert.Contains(t, code, "pb.UnimplementedUsersServiceServer")
				assert.Contains(t, runtime, "status.Errorf(codes.Code(c)")
				assert.Contains(t, reg, "pb.RegisterUsersServiceServer(s, NewUsersServer(db))")
				assert.Contains(t, main, "reflection.Register(s)")
				assert.Contains(t, gen, "protoc-gen-go-grpc")
			}
			assert.Contains(t, read(t, dir, "go.mod"), "module example.com/shop")
			assert.Contains(t, read(t, dir, "buf.yaml"), "- path: proto")
			assert.Contains(t, read(t, dir, "README.md"), "| users | `UsersService` | Get, List, Create, Update, Upsert, Delete |")
		}
	}
}

func TestDialects(t *testing.T) {
	for driver, want := range map[string][]string{
		schema.Postgres: {`" RETURNING "+strings.Join(idents, ", ")`, `" DEFAULT VALUES"`, `" ON CONFLICT ("`, `LIMIT %d OFFSET %d`},
		schema.SQLite:   {`" RETURNING "+strings.Join(idents, ", ")`, `" ON CONFLICT ("`},
		schema.MySQL:    {`res.LastInsertId()`, `" () VALUES ()"`, `" ON DUPLICATE KEY UPDATE "`},
		schema.Oracle:   {`sql.Out{Dest: &id}`, `"MERGE INTO "`, `OFFSET %d ROWS FETCH NEXT %d ROWS ONLY`},
	} {
		dir := t.TempDir()
		require.NoError(t, Generate(schematest.Sample(driver), Options{Dst: dir}))
		runtime := read(t, dir, "server/dbengine.go")
		for _, w := range want {
			assert.Contains(t, runtime, w, driver)
		}
	}
}

func TestTypes(t *testing.T) {
	s, err := schema.FromDDL(`CREATE TYPE mood AS ENUM ('a','b');
CREATE TABLE ev (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), tags text[], days date[], at timestamptz[],
 data jsonb, docs jsonb[], feeling mood, price numeric(10,2) NOT NULL, t time, n int2, big int8 NOT NULL)`, schema.Postgres, "x")
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, Generate(s, Options{Dst: dir}))

	p := read(t, dir, "proto/db/v1/ev.proto")
	for _, want := range []string{
		"optional string id = 1;", "repeated string tags = 2;", "repeated string days = 3;",
		"repeated google.protobuf.Timestamp at = 4;", "google.protobuf.Value data = 5;", "repeated google.protobuf.Value docs = 6;",
		"optional string feeling = 7;", "string price = 8;", "optional string t = 9;", "optional int32 n = 10;", "int64 big = 11;",
		`import "google/protobuf/struct.proto";`,
	} {
		assert.Contains(t, p, want)
	}
	code := read(t, dir, "server/ev.go")
	assert.Contains(t, code, `value: "CAST(%s AS jsonb)"`)
	assert.Contains(t, code, `value: "CAST(%s AS mood)"`)
	assert.Contains(t, code, "pgArray(&a1)")
	assert.Contains(t, code, `"time"`)
	assert.Contains(t, read(t, dir, "server/dbengine.go"), "pgtype.NewMap()")

	my, err := schema.FromDDL("CREATE TABLE u (id int unsigned AUTO_INCREMENT PRIMARY KEY, big bigint unsigned NOT NULL, tags json)", schema.MySQL, "x")
	require.NoError(t, err)
	require.NoError(t, Generate(my, Options{Dst: dir}))
	p = read(t, dir, "proto/db/v1/u.proto")
	assert.Contains(t, p, "optional uint32 id = 1;")
	assert.Contains(t, p, "uint64 big = 2;")
	assert.NotContains(t, read(t, dir, "server/u.go"), "CAST(")
}

func TestStableNumbers(t *testing.T) {
	dir := t.TempDir()
	ddl := func(cols string) *schema.Schema {
		s, err := schema.FromDDL("CREATE TABLE t (id serial PRIMARY KEY, "+cols+")", schema.Postgres, "x")
		require.NoError(t, err)
		return s
	}
	require.NoError(t, Generate(ddl("a text, b int, c bool"), Options{Dst: dir}))
	assert.Contains(t, read(t, dir, "proto/db/v1/t.proto"), "optional bool c = 4;")

	// drop b, add d before c
	require.NoError(t, Generate(ddl("a text, d date, c bool"), Options{Dst: dir}))
	p := read(t, dir, "proto/db/v1/t.proto")
	assert.Contains(t, p, "reserved 3;\n  reserved \"b\";")
	assert.Contains(t, p, "optional string a = 2;")
	assert.Contains(t, p, "optional string d = 5;")
	assert.Contains(t, p, "optional bool c = 4;")

	// again: unchanged, b stays reserved; b comes back with a new number
	require.NoError(t, Generate(ddl("a text, d date, c bool"), Options{Dst: dir}))
	assert.Equal(t, p, read(t, dir, "proto/db/v1/t.proto"))
	require.NoError(t, Generate(ddl("a text, d date, c bool, b int"), Options{Dst: dir}))
	p = read(t, dir, "proto/db/v1/t.proto")
	assert.Contains(t, p, "reserved 3;\n\n")
	assert.Contains(t, p, "optional int32 b = 6;")

	// edited scaffolding is kept
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Makefile"), []byte("mine\n"), 0o644))
	require.NoError(t, Generate(ddl("a text"), Options{Dst: dir}))
	assert.Equal(t, "mine\n", read(t, dir, "Makefile"))
}

func TestParseNumbers(t *testing.T) {
	n, err := parseNumbers(`message X {
  reserved 2, 9 to 11;
  reserved "old", "older";
  // comment = 5;
  optional int64 id = 1;
  repeated google.protobuf.Timestamp at = 3 [deprecated = true];
  message Inner { int32 deep = 7; }
}
message Y { int32 y = 4; }`, "X")
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"id": 1, "at": 3}, n.Fields)
	assert.Equal(t, []int{2, 9, 10, 11}, n.Reserved)
	assert.Equal(t, []string{"old", "older"}, n.ReservedNames)

	n, err = parseNumbers("message Other {}", "X")
	require.NoError(t, err)
	assert.Nil(t, n)
}

func TestNames(t *testing.T) {
	assert.Equal(t, "UserId_2", goCamel("user_id_2"))
	assert.Equal(t, "XFoo", goCamel("_foo"))
	assert.Equal(t, "K_1", goCamel("k_1"))
	assert.Equal(t, "userId", jsonName("user_id_"))
	assert.Equal(t, "events_linux_table", fileName("events_linux"))
	assert.Equal(t, "x_test_table", fileName("x_test"))
	assert.Equal(t, "linux", fileName("linux"))

	tb := newTable(&schema.Schema{Driver: schema.Postgres}, schema.Table{Name: "list_request", Columns: []schema.Column{
		{Name: "name"}, {Name: "get_name"}, {Name: "string"}, {Name: "userId"}, {Name: "user_id"},
	}})
	assert.Equal(t, "ListRequestRow", tb.Message)
	names := make([]string, len(tb.Fields))
	for i, f := range tb.Fields {
		names[i] = f.Name
	}
	assert.Equal(t, []string{"name", "get_name_2", "string_2", "user_id", "user_id_2"}, names)
}

func TestOptions(t *testing.T) {
	opt := Options{}
	require.NoError(t, opt.Normalize("my shop"))
	assert.Equal(t, Options{Package: "db.v1", Module: "example.com/my_shop", Transport: GRPC}, opt)

	opt = Options{Package: "Shop.API.v2beta1", Transport: "Connect-Go", Module: "github.com/me/shop"}
	require.NoError(t, opt.Normalize(""))
	assert.Equal(t, Options{Package: "shop.api.v2beta1", Module: "github.com/me/shop", Transport: Connect}, opt)

	assert.ErrorIs(t, (&Options{Transport: "http"}).Normalize(""), ErrTransport)
	assert.Error(t, (&Options{Package: "1bad"}).Normalize(""))
	assert.Error(t, (&Options{Module: "bad module"}).Normalize(""))
	assert.Error(t, Generate(&schema.Schema{Driver: "db2"}, Options{Dst: t.TempDir()}))
}
