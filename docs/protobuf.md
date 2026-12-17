# Protocol Buffers API with a Go server

`-lang proto` turns the tables of a database into a ready gRPC (or Connect) API:

- a `.proto` file per table with a row message and a service with
  Get, List, Create, Update, Upsert and Delete, as far as the table allows them,
- the [buf](https://buf.build) setup that compiles them,
- a Go server that implements every service over `database/sql`, with the SQL written for the database,
- `cmd/server`, which opens the database and serves.

It works with PostgreSQL, MySQL/MariaDB, SQLite and Oracle, from a live database, from `CREATE TABLE`
statements or from a design (DBML, Mermaid, Prisma, D2, draw.io, PlantUML, OpenAPI).

```sh
go run github.com/ruslanBik4/dbEngine/cmd/generate_db -driver postgres -db_url "$DATABASE_URL" \
    -lang proto -package shop.v1 -module github.com/me/shop-api -dst_path ./shop-api
cd shop-api
make tools      # buf, protoc-gen-go, protoc-gen-go-grpc (or protoc-gen-connect-go)
make generate   # gen/ from proto/, go mod tidy
DATABASE_URL="$DATABASE_URL" make run
```

| Flag         |                                                                                                    |
|--------------|----------------------------------------------------------------------------------------------------|
| `-lang`      | `proto` (also `protobuf`, `grpc`; `connect` selects the Connect transport)                         |
| `-transport` | `grpc` (default): [grpc-go](https://github.com/grpc/grpc-go). `connect`: [connect-go](https://connectrpc.com) |
| `-package`   | protobuf package, `db.v1` by default; `.v1` is added when the last part is not a version          |
| `-module`    | Go module path of the output, `example.com/<database>` by default                                 |

In Go:

```go
s, err := schema.FromDDL(ddl, schema.Postgres, "shop")
if err != nil {
	return err
}
err = proto.Generate(s, proto.Options{Dst: "shop-api", Package: "shop.v1", Module: "github.com/me/shop-api",
	Transport: proto.Connect})
```

## Transports

|                  | `grpc` (default)                                    | `connect`                                                          |
|------------------|-----------------------------------------------------|--------------------------------------------------------------------|
| server           | `grpc.Server`, `server.Register(s, db)`             | `net/http`, `server.Register(mux, db, opts...)`                    |
| protocols        | gRPC                                                | gRPC, gRPC-Web and Connect (HTTP/JSON or binary) on one port        |
| browsers         | need a proxy (Envoy, grpc-web)                      | call it directly: `POST /shop.v1.UsersService/GetUsers` with JSON   |
| `cmd/server`     | port 50051, reflection, health                      | port 8080, HTTP/1.1 + h2c, reflection                              |

The service code is the same for both: `server/<table>.go` has a `<Table>Server` with plain
`func (ctx, *Request) (*Response, error)` methods; for Connect a small handler adapts them.

## The output

```
buf.yaml, buf.gen.yaml     buf module in proto/, code into gen/
Makefile                   tools, generate, lint, breaking, build, run
go.mod, README.md
proto/shop/v1/users.proto  one file per table
server/dbengine.go         generic operations, type conversions, errors
server/users.go            UsersServer: the service of the table
server/server.go           Register and ServiceNames for all tables
cmd/server/main.go         opens the database and serves
```

The `.proto` files and the generated Go files in `server/` are rewritten on every run; generated files of
dropped tables are removed, your own files in `server/` are kept. The other files are written only when they
are missing, so `go.mod`, the Makefile, the README and `cmd/server` can be edited.

## Services

For a table `users` the file `proto/shop/v1/users.proto` declares `message Users` and:

```proto
service UsersService {
  rpc GetUsers(GetUsersRequest) returns (GetUsersResponse);
  rpc ListUsers(ListUsersRequest) returns (ListUsersResponse);
  rpc CreateUsers(CreateUsersRequest) returns (CreateUsersResponse);
  rpc UpdateUsers(UpdateUsersRequest) returns (UpdateUsersResponse);
  rpc UpsertUsers(UpsertUsersRequest) returns (UpsertUsersResponse);
  rpc DeleteUsers(DeleteUsersRequest) returns (DeleteUsersResponse);
}
```

| Method | Present when                     | Does                                                                                         |
|--------|----------------------------------|----------------------------------------------------------------------------------------------|
| Get    | the table has a primary key      | the row by its key; `NOT_FOUND` when there is none                                           |
| List   | always (the only one for views)  | a page: `page_size` (50 by default, at most 1000), opaque `page_token` / `next_page_token`  |
| Create | a table, not a view              | inserts and returns the row as stored, with the generated key and the defaults               |
| Update | a key and other columns          | the fields of `update_mask` (all non-key fields when it is empty) of the row with the key   |
| Upsert | a unique key to match rows on    | `ON CONFLICT` / `ON DUPLICATE KEY UPDATE` / `MERGE`, then returns the row                    |
| Delete | the table has a primary key      | removes the row; `NOT_FOUND` when there is none                                              |

Requests and responses follow buf's `STANDARD` lint rules (`buf lint` passes): every method has its
own `<Method><Message>Request` / `Response`, rows travel in a `row` field.

Unset optional fields of columns with a default are left out of `INSERT` (and of upserts), so the
database fills them: `created_at DEFAULT now()`, `id uuid DEFAULT gen_random_uuid()`, `serial`. Keys the
database fills are read back with `RETURNING` (PostgreSQL, SQLite), `LAST_INSERT_ID()` (MySQL) or
`RETURNING … INTO` (Oracle identity columns).

Errors are gRPC status codes: a duplicate key is `ALREADY_EXISTS`, a foreign key violation
`FAILED_PRECONDITION`, a NULL in a `NOT NULL` column, a bad enum value or a value out of range
`INVALID_ARGUMENT`. Other database errors are logged and answered as `INTERNAL` without details.

## Types

| Column                                  | Field                                                      |
|-----------------------------------------|------------------------------------------------------------|
| boolean                                 | `bool`                                                     |
| smallint, integer / bigint              | `int32` / `int64`; MySQL `UNSIGNED`: `uint32` / `uint64`   |
| real / double                           | `float` / `double`                                         |
| numeric, decimal, money                 | `string`, exact                                            |
| date / time                             | `string` `YYYY-MM-DD` / `HH:MM:SS[.ffffff]`                |
| timestamp, timestamptz, datetime        | `google.protobuf.Timestamp`                                |
| json, jsonb                             | `google.protobuf.Value` (any JSON value)                   |
| uuid, text, enums, domains, other types | `string`; types without a mapping are cast in SQL          |
| bytea, blob                             | `bytes`                                                    |
| PostgreSQL arrays                       | `repeated`                                                 |

Columns that are nullable, have a default or are a generated key are proto3 `optional`, so an unset
field is told from a zero value. An empty `repeated` field writes the column default, an empty array
for `NOT NULL` columns, or NULL.

Field names are the snake_case column names; when two columns would give the same field, JSON or Go
name (`userId` and `user_id`), or a name protoc-gen-go reserves (`string`, `descriptor`), a suffix
`_2` is added. File names that Go would read as a test or a build constraint (`events_linux`) get `_table`.

## Stable field numbers

A changed field number breaks every client, so the generator never renumbers. When `proto/` already holds
the file of a table, its numbers are kept, new columns get numbers after the highest one used, and the
numbers and names of dropped columns become `reserved`:

```proto
message Users {
  reserved 3;
  reserved "phone";

  optional int64 id = 1;
  string name = 2;
  string email = 4;   // added later
}
```

Commit `proto/` and run `make breaking` (`buf breaking` against the main branch) in CI to catch the rest,
such as a changed column type. The hosted API has no earlier files, so there numbers follow the columns;
generate into your repository (command line or the MCP tool with `dst_dir`) to keep them.

## Tested

All four databases with both transports were generated, compiled with protoc and built with `go vet`, and
`buf lint` passes on them. The servers were run against PostgreSQL 16 (arrays, jsonb, uuid default, enum,
numeric, time, composite key with a timestamp, field masks, upsert, paging, error codes; gRPC, Connect and
plain HTTP/JSON) and SQLite. MySQL and Oracle output was compiled, not run.
