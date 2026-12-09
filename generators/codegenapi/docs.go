// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package codegenapi

import "strings"

// Name, description and tags of the service, for marketplaces and directories.
const (
	Name        = "dbEngine codegen"
	Description = "Generates typed models and data-access code (C# Dapper, Rust sqlx, Kotlin Exposed, C++ SOCI, " +
		"Python dataclasses + DB-API) from SQL CREATE TABLE statements for PostgreSQL, MySQL, MariaDB, SQLite and Oracle."
	Source = "https://github.com/ruslanBik4/dbEngine"
)

// Endpoint paths, relative to where the API is mounted.
const (
	GeneratePath = "/v1/generate"
	PreviewPath  = "/v1/preview"
	OpenAPIPath  = "/openapi.json"
	HealthPath   = "/healthz"
)

// Tags of the service.
var Tags = []string{"code-generation", "sql", "database", "orm", "developer-tools", "csharp", "rust", "kotlin", "cpp", "python"}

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
	},
	"required": []string{"database", "ddl"},
}

// RequestSchema is the JSON Schema of Request.
var RequestSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"database": map[string]any{
			"type": "string", "enum": []string{"postgres", "mysql", "mariadb", "sqlite", "oracle"},
			"description": "SQL dialect of the DDL and of the SQL in the generated code",
		},
		"language": map[string]any{
			"type": "string", "enum": []string{"csharp", "rust", "kotlin", "cpp", "python"},
			"description": "csharp = Dapper, rust = sqlx (no oracle), kotlin = Exposed, cpp = SOCI, python = dataclasses + DB-API",
		},
		"ddl": map[string]any{
			"type":        "string",
			"description": "CREATE TABLE statements (plus optional CREATE UNIQUE INDEX, ALTER TABLE ... ADD PRIMARY KEY/UNIQUE, COMMENT ON)",
		},
		"package": map[string]any{
			"type": "string", "description": "namespace (C#), package (Kotlin) or namespace (C++); ignored for Rust and Python",
		},
	},
	"required": []string{"database", "language", "ddl"},
}

// ResponseSchema is the JSON Schema of Response.
var ResponseSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"language": map[string]any{"type": "string"},
		"library":  map[string]any{"type": "string"},
		"database": map[string]any{"type": "string"},
		"package":  map[string]any{"type": "string"},
		"tables":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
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
}

// Info is the free description of the service; base is the path the API is
// mounted at ("" or "/api/codegen").
func Info(base string, pay Payment) map[string]any {
	payment := map[string]any{"protocol": "x402", "scheme": "exact", "asset": "USDC", "network": pay.Network,
		"price": pay.Price, "payTo": pay.PayTo}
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
		"endpoints": []map[string]string{
			{"method": "POST", "path": base + GeneratePath, "paid": "yes", "description": "generate code from DDL"},
			{"method": "POST", "path": base + PreviewPath, "paid": "no", "description": "tables, columns and keys read from DDL"},
			{"method": "GET", "path": base + OpenAPIPath, "paid": "no", "description": "OpenAPI 3.1 description"},
		},
		"example": ExampleRequest,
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

	payNote := " Paid with x402 (USDC, " + pay.Network + ", " + pay.Price + " per call)."
	if pay.Free {
		payNote = ""
	}

	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{"title": Name, "version": "1.0.0", "description": Description + payNote,
			"license": map[string]any{"name": "BSD-3-Clause"}},
		"servers": []map[string]any{{"url": server}},
		"paths": map[string]any{
			base + GeneratePath: map[string]any{"post": map[string]any{
				"operationId": "generate", "summary": "Generate models and data-access code from DDL",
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
				"operationId": "preview", "summary": "Tables, columns and keys read from DDL (free)",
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
	return map[string]any{
		"protocols": []any{map[string]any{"x402": map[string]any{"network": pay.Network}}},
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
