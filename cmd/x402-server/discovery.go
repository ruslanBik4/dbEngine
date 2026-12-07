// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	x402 "github.com/x402-foundation/x402/go/v2"
	"github.com/x402-foundation/x402/go/v2/extensions/bazaar"
	extypes "github.com/x402-foundation/x402/go/v2/extensions/types"
	x402http "github.com/x402-foundation/x402/go/v2/http"
)

const (
	serviceName = "dbEngine codegen"
	serviceDesc = "Generates typed models and data-access code (C# Dapper, Rust sqlx, Kotlin Exposed, C++ SOCI) " +
		"from SQL CREATE TABLE statements for PostgreSQL, MySQL, MariaDB, SQLite and Oracle."
	generatePath = "/v1/generate"
	previewPath  = "/v1/preview"
)

var serviceTags = []string{"code-generation", "sql", "database", "orm", "developer-tools", "csharp", "rust", "kotlin", "cpp"}

var exampleRequest = map[string]any{
	"database": "postgres",
	"language": "csharp",
	"package":  "Shop.Data",
	"ddl":      "CREATE TABLE customers (id serial PRIMARY KEY, email varchar(120) NOT NULL UNIQUE, name text);",
}

var exampleResponse = map[string]any{
	"language": "csharp",
	"library":  "Dapper",
	"database": "postgres",
	"package":  "Shop.Data",
	"tables":   []string{"customers"},
	"files": []map[string]string{
		{"path": "Customers.cs", "content": "namespace Shop.Data;\n// model + CustomersRepository with Find/Insert/Update/Upsert/Delete ..."},
	},
}

// requestSchema is the JSON Schema of the body of /v1/generate.
var requestSchema = extypes.JSONSchema{
	"type": "object",
	"properties": map[string]any{
		"database": map[string]any{
			"type": "string", "enum": []string{"postgres", "mysql", "mariadb", "sqlite", "oracle"},
			"description": "SQL dialect of the DDL and of the SQL in the generated code",
		},
		"language": map[string]any{
			"type": "string", "enum": []string{"csharp", "rust", "kotlin", "cpp"},
			"description": "csharp = Dapper, rust = sqlx (no oracle), kotlin = Exposed, cpp = SOCI",
		},
		"ddl": map[string]any{
			"type": "string", "description": "CREATE TABLE statements (plus optional CREATE UNIQUE INDEX, ALTER TABLE ... ADD PRIMARY KEY/UNIQUE, COMMENT ON)",
		},
		"package": map[string]any{
			"type": "string", "description": "namespace (C#), package (Kotlin) or namespace (C++); ignored for Rust",
		},
	},
	"required": []string{"database", "language", "ddl"},
}

var responseSchema = extypes.JSONSchema{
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

// routes is the paid route of the service with its Bazaar discovery metadata.
func (cfg *config) routes() (x402http.RoutesConfig, error) {
	ext, err := bazaar.DeclareDiscoveryExtension(extypes.MethodPOST, exampleRequest, requestSchema,
		extypes.BodyTypeJSON, &extypes.OutputConfig{Example: exampleResponse, Schema: responseSchema})
	if err != nil {
		return nil, err
	}

	route := x402http.RouteConfig{
		Accepts: x402http.PaymentOptions{
			{Scheme: "exact", PayTo: cfg.PayTo, Price: cfg.Price, Network: x402.Network(cfg.Network)},
		},
		Description: serviceDesc,
		MimeType:    "application/json",
		ServiceName: serviceName,
		Tags:        serviceTags,
		Extensions:  map[string]any{extypes.BAZAAR.Key(): ext},
	}
	if cfg.PublicURL != "" {
		route.Resource = cfg.PublicURL + generatePath
	}

	return x402http.RoutesConfig{"POST " + generatePath: route}, nil
}

// info is the free description of the service at GET /.
func (cfg *config) info() map[string]any {
	payment := map[string]any{"protocol": "x402", "scheme": "exact", "asset": "USDC", "network": cfg.Network,
		"price": cfg.Price, "payTo": cfg.PayTo}
	if cfg.Free {
		payment = map[string]any{"protocol": "none (development mode)"}
	}

	return map[string]any{
		"name":        serviceName,
		"description": serviceDesc,
		"source":      "https://github.com/ruslanBik4/dbEngine",
		"payment":     payment,
		"languages":   languages,
		"databases":   []string{"postgres", "mysql", "mariadb", "sqlite", "oracle"},
		"endpoints": []map[string]string{
			{"method": "POST", "path": generatePath, "paid": "yes", "description": "generate code from DDL"},
			{"method": "POST", "path": previewPath, "paid": "no", "description": "tables, columns and keys read from DDL"},
			{"method": "GET", "path": "/openapi.json", "paid": "no", "description": "OpenAPI 3.1 description"},
			{"method": "GET", "path": "/healthz", "paid": "no", "description": "health check"},
		},
		"example": exampleRequest,
	}
}

// openAPI is the OpenAPI 3.1 document of the service.
func (cfg *config) openAPI() map[string]any {
	server := cfg.PublicURL
	if server == "" {
		server = "/"
	}
	body := map[string]any{"required": true, "content": map[string]any{
		"application/json": map[string]any{"schema": requestSchema, "example": exampleRequest}}}
	errResp := map[string]any{"description": "invalid request (not charged)", "content": map[string]any{
		"application/json": map[string]any{"schema": map[string]any{"type": "object",
			"properties": map[string]any{"error": map[string]any{"type": "string"}}}}}}

	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{"title": serviceName, "version": "1.0.0", "description": serviceDesc +
			" Paid with x402 (USDC, " + cfg.Network + ", " + cfg.Price + " per call).",
			"license": map[string]any{"name": "BSD-3-Clause"}},
		"servers": []map[string]any{{"url": server}},
		"paths": map[string]any{
			generatePath: map[string]any{"post": map[string]any{
				"operationId": "generate", "summary": "Generate models and data-access code from DDL",
				"x-payment":   map[string]any{"protocol": "x402", "price": cfg.Price, "network": cfg.Network},
				"requestBody": body,
				"responses": map[string]any{
					"200": map[string]any{"description": "generated files", "content": map[string]any{
						"application/json": map[string]any{"schema": responseSchema, "example": exampleResponse}}},
					"400": errResp,
					"402": map[string]any{"description": "payment required (x402)"},
				},
			}},
			previewPath: map[string]any{"post": map[string]any{
				"operationId": "preview", "summary": "Tables, columns and keys read from DDL (free)",
				"requestBody": body,
				"responses":   map[string]any{"200": map[string]any{"description": "tables"}, "400": errResp},
			}},
		},
	}
}
