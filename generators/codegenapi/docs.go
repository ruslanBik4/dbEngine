// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package codegenapi

import "strings"

// Name, description and tags of the service, for marketplaces and directories.
const (
	Name        = "dbEngine codegen"
	Description = "Generates typed models and data-access code (C# Dapper, Rust sqlx, Kotlin Exposed, C++ SOCI, " +
		"Python dataclasses + DB-API) or a Protocol Buffers API with a Go gRPC/Connect server for PostgreSQL, MySQL, MariaDB, SQLite and Oracle from SQL CREATE TABLE " +
		"statements or from a database design in DBML (dbdiagram.io), Mermaid erDiagram, Prisma schema or D2; " +
		"a design also gets the CREATE TABLE DDL for the chosen database."
	Source = "https://github.com/ruslanBik4/dbEngine"
)

// Endpoint paths, relative to where the API is mounted.
const (
	GeneratePath = "/v1/generate"
	PreviewPath  = "/v1/preview"
	OpenAPIPath  = "/openapi.json"
	HealthPath   = "/healthz"
	MCPPath      = "/mcp" // free MCP server (Streamable HTTP): design_to_ddl and preview
)

// MCPNote tells MCP clients of the public server what it does. The arguments
// are kept for compatibility.
func MCPNote(_, _ string) string {
	return "This hosted server turns designs and DDL into DDL and previews; it does not generate code or connect to databases."
}

// Tags of the service.
var Tags = []string{"code-generation", "sql", "database", "orm", "developer-tools", "csharp", "rust", "kotlin", "cpp", "python",
	"protobuf", "grpc", "connect", "dbml", "mermaid", "prisma", "d2", "schema-design", "ddl"}

// ExampleDesignRequest is a request with a design instead of DDL.
var ExampleDesignRequest = map[string]any{
	"language": "python",
	"format":   "dbml",
	"design": "Project shop { database_type: 'PostgreSQL' }\n" +
		"Table customers {\n  id int [pk, increment]\n  email varchar(120) [not null, unique]\n}\n" +
		"Table orders {\n  id bigint [pk, increment]\n  customer_id int [not null, ref: > customers.id]\n  total decimal(10,2)\n}",
}

// ExampleRequest is a request body for docs and discovery metadata.
var ExampleRequest = map[string]any{
	"database": "postgres",
	"language": "csharp",
	"package":  "Shop.Data",
	"ddl":      "CREATE TABLE customers (id serial PRIMARY KEY, email varchar(120) NOT NULL UNIQUE, name text);",
}

// ExampleResponse is a shortened answer to ExampleRequest.
var ExampleResponse = map[string]any{
	"language": "csharp",
	"library":  "Dapper",
	"database": "postgres",
	"package":  "Shop.Data",
	"tables":   []string{"customers"},
	"files": []map[string]string{
		{"path": "Customers.cs", "content": "namespace Shop.Data;\n// model + CustomersRepository with Find/Insert/Update/Upsert/Delete ..."},
	},
}

// PreviewSchema is the JSON Schema of the preview request: Request without language and package.
var PreviewSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"database": RequestSchema["properties"].(map[string]any)["database"],
		"ddl":      RequestSchema["properties"].(map[string]any)["ddl"],
		"design":   RequestSchema["properties"].(map[string]any)["design"],
		"format":   RequestSchema["properties"].(map[string]any)["format"],
	},
	"anyOf": RequestSchema["anyOf"],
}

// RequestSchema is the JSON Schema of Request.
var RequestSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"database": map[string]any{
			"type": "string", "enum": []string{"postgres", "mysql", "mariadb", "sqlite", "oracle"},
			"description": "SQL dialect of the DDL and of the SQL in the generated code; required with ddl. " +
				"With a design it defaults to the database the design names, else postgres",
		},
		"language": map[string]any{
			"type": "string", "enum": []string{"csharp", "rust", "kotlin", "cpp", "python", "proto"},
			"description": "csharp = Dapper, rust = sqlx (no oracle), kotlin = Exposed, cpp = SOCI, python = dataclasses + DB-API, " +
				"proto = .proto files (a row message and a CRUD service per table), buf setup and a Go server over database/sql",
		},
		"transport": map[string]any{
			"type": "string", "enum": []string{"grpc", "connect"},
			"description": "proto only: the Go server, grpc = google.golang.org/grpc (default), " +
				"connect = connectrpc.com/connect (gRPC, gRPC-Web and HTTP/JSON on one handler)",
		},
		"module": map[string]any{
			"type": "string", "description": "proto only: Go module path of the generated server, example.com/db by default",
		},
		"ddl": map[string]any{
			"type":        "string",
			"description": "CREATE TABLE statements (plus optional CREATE UNIQUE INDEX, ALTER TABLE ... ADD PRIMARY KEY/UNIQUE, COMMENT ON)",
		},
		"design": map[string]any{
			"type": "string",
			"description": "instead of ddl: a database design in DBML (dbdiagram.io), Mermaid erDiagram (a Markdown file " +
				"with a mermaid block works), Prisma schema or D2 sql_table shapes; it is turned into CREATE TABLE " +
				"statements for the database, returned as ddl",
		},
		"format": map[string]any{
			"type": "string", "enum": []string{"dbml", "mermaid", "prisma", "d2"},
			"description": "format of the design; found from the text when omitted",
		},
		"package": map[string]any{
			"type": "string", "description": "namespace (C#), package (Kotlin), namespace (C++) or protobuf package " +
				"(proto, db.v1 by default; .v1 is added without a version); ignored for Rust and Python",
		},
	},
	"required": []string{"language"},
	"anyOf":    []any{map[string]any{"required": []string{"database", "ddl"}}, map[string]any{"required": []string{"design"}}},
}

// ResponseSchema is the JSON Schema of Response.
var ResponseSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"language":  map[string]any{"type": "string"},
		"library":   map[string]any{"type": "string"},
		"database":  map[string]any{"type": "string"},
		"package":   map[string]any{"type": "string"},
		"transport": map[string]any{"type": "string", "description": "proto: grpc or connect"},
		"module":    map[string]any{"type": "string", "description": "proto: Go module path"},
		"tables":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"ddl":       map[string]any{"type": "string", "description": "CREATE TABLE statements made from the design"},
		"files": map[string]any{"type": "array", "items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path":    map[string]any{"type": "string"},
				"content": map[string]any{"type": "string"},
			},
		}},
	},
}

// Payment says how the generate endpoint is paid, for the docs.
type Payment struct {
	Network string // CAIP-2 network id
	Price   string // "$0.01"
	PayTo   string // wallet address
	Free    bool   // payments are off (development)
	Contact string // owner's e-mail, put into the OpenAPI info
	// Alternatives are other networks that take the same price, such as Solana
	Alternatives []PaymentOption
}

// PaymentOption is another network the endpoint is paid on.
type PaymentOption struct {
	Network string // CAIP-2 network id
	PayTo   string // wallet address on that network
}

// Networks are the CAIP-2 ids of every network the endpoint is paid on.
func (pay Payment) Networks() []string {
	networks := []string{pay.Network}
	for _, a := range pay.Alternatives {
		networks = append(networks, a.Network)
	}

	return networks
}

// Info is the free description of the service; base is the path the API is
// mounted at ("" or "/api/codegen").
func Info(base string, pay Payment) map[string]any {
	payment := map[string]any{"protocol": "x402", "scheme": "exact", "asset": "USDC", "network": pay.Network,
		"price": pay.Price, "payTo": pay.PayTo}
	if len(pay.Alternatives) > 0 {
		alternatives := make([]map[string]any, 0, len(pay.Alternatives))
		for _, a := range pay.Alternatives {
			alternatives = append(alternatives, map[string]any{"network": a.Network, "payTo": a.PayTo})
		}
		payment["alternatives"] = alternatives
	}
	if pay.Free {
		payment = map[string]any{"protocol": "none (development mode)"}
	}

	return map[string]any{
		"name":        Name,
		"description": Description,
		"source":      Source,
		"payment":     payment,
		"languages":   Languages,
		"databases":   []string{"postgres", "mysql", "mariadb", "sqlite", "oracle"},
		"designs":     Formats,
		"endpoints": []map[string]string{
			{"method": "POST", "path": base + GeneratePath, "paid": "yes", "description": "generate code from DDL or a design"},
			{"method": "POST", "path": base + PreviewPath, "paid": "no",
				"description": "tables, columns and keys read from DDL; a design also gets its CREATE TABLE DDL"},
			{"method": "GET", "path": base + OpenAPIPath, "paid": "no", "description": "OpenAPI 3.1 description"},
			{"method": "POST", "path": base + MCPPath, "paid": "no",
				"description": "MCP server (Streamable HTTP) with the tools design_to_ddl and preview"},
		},
		"example":       ExampleRequest,
		"exampleDesign": ExampleDesignRequest,
	}
}

// OpenAPI is the OpenAPI 3.1 document of the API; server is the public URL
// of the site ("" for relative), base the path the API is mounted at.
func OpenAPI(server, base string, pay Payment) map[string]any {
	if server == "" {
		server = "/"
	}
	body := map[string]any{"required": true, "content": map[string]any{
		"application/json": map[string]any{"schema": RequestSchema, "example": ExampleRequest}}}
	previewBody := map[string]any{"required": true, "content": map[string]any{
		"application/json": map[string]any{"schema": PreviewSchema,
			"example": map[string]any{"database": ExampleRequest["database"], "ddl": ExampleRequest["ddl"]}}}}
	errResp := map[string]any{"description": "invalid request (not charged)", "content": map[string]any{
		"application/json": map[string]any{"schema": map[string]any{"type": "object",
			"properties": map[string]any{"error": map[string]any{"type": "string"}}}}}}

	payNote := " Paid with x402 (USDC, " + strings.Join(pay.Networks(), " or ") + ", " + pay.Price + " per call)."
	if pay.Free {
		payNote = ""
	}

	info := map[string]any{"title": Name, "version": "1.0.0", "description": Description + payNote,
		"license": map[string]any{"name": "BSD-3-Clause"}}
	if pay.Contact != "" {
		info["contact"] = map[string]any{"email": pay.Contact, "url": Source}
	}

	return map[string]any{
		"openapi": "3.1.0",
		"info":    info,
		"servers": []map[string]any{{"url": server}},
		"paths": map[string]any{
			base + GeneratePath: map[string]any{"post": map[string]any{
				"operationId": "generate", "summary": "Generate models and data-access code from DDL or a DBML, Mermaid, Prisma, D2, draw.io, PlantUML or OpenAPI design",
				"x-payment-info": PaymentInfo(pay),
				"security":       []any{},
				"requestBody":    body,
				"responses": map[string]any{
					"200": map[string]any{"description": "generated files", "content": map[string]any{
						"application/json": map[string]any{"schema": ResponseSchema, "example": ExampleResponse}}},
					"400": errResp,
					"402": map[string]any{"description": "payment required (x402)"},
				},
			}},
			base + PreviewPath: map[string]any{"post": map[string]any{
				"operationId": "preview", "summary": "Tables, columns and keys read from DDL; DDL made from a design (free)",
				"security":    []any{},
				"requestBody": previewBody,
				"responses":   map[string]any{"200": map[string]any{"description": "tables"}, "400": errResp},
			}},
		},
	}
}

// PaymentInfo is the x-payment-info of the paid operation in the OpenAPI
// document, as x402scan and agentcash discovery read it.
func PaymentInfo(pay Payment) map[string]any {
	protocols := make([]any, 0, 1+len(pay.Alternatives))
	for _, network := range pay.Networks() {
		protocols = append(protocols, map[string]any{"x402": map[string]any{"network": network}})
	}

	return map[string]any{
		"protocols": protocols,
		"price":     map[string]any{"mode": "fixed", "currency": "USD", "amount": strings.TrimPrefix(pay.Price, "$")},
	}
}

// WellKnown is the /.well-known/x402 document of a site that serves the API
// at server+base: the paid resources, for x402 indexers.
func WellKnown(server, base string) map[string]any {
	return map[string]any{
		"version":   1,
		"resources": []string{strings.TrimRight(server, "/") + base + GeneratePath},
	}
}
