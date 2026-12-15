// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	x402 "github.com/x402-foundation/x402/go/v2"

	"github.com/ruslanBik4/dbEngine/x402pay"
)

func testServer(t *testing.T, env map[string]string, withPaywall bool) *httptest.Server {
	t.Helper()
	cfg, err := x402pay.LoadConfig(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	var p *x402pay.Paywall
	if withPaywall {
		if p, err = x402pay.New(cfg, "/v1/generate", supportsTestnet{}); err != nil {
			t.Fatal(err)
		}
		if err := p.Initialize(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(newService(cfg, slog.New(slog.NewTextHandler(io.Discard, nil))).handler(p))
	t.Cleanup(srv.Close)

	return srv
}

// supportsTestnet is a facilitator that is never asked to verify here.
type supportsTestnet struct{}

func (supportsTestnet) Verify(context.Context, []byte, []byte) (*x402.VerifyResponse, error) {
	return &x402.VerifyResponse{IsValid: false, InvalidReason: "test"}, nil
}

func (supportsTestnet) Settle(context.Context, []byte, []byte) (*x402.SettleResponse, error) {
	return &x402.SettleResponse{}, nil
}

func (supportsTestnet) GetSupported(context.Context) (x402.SupportedResponse, error) {
	return x402.SupportedResponse{Kinds: []x402.SupportedKind{{X402Version: 2, Scheme: "exact", Network: x402pay.BaseSepolia}}}, nil
}

func post(t *testing.T, url string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var res map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&res)

	return resp.StatusCode, res
}

const ddl = `CREATE TABLE customers (id serial PRIMARY KEY, email varchar(120) NOT NULL UNIQUE, name text);`

func TestFreeMode(t *testing.T) {
	srv := testServer(t, map[string]string{"X402_FREE": "1"}, false)

	status, res := post(t, srv.URL+"/v1/generate", map[string]string{"database": "postgres", "language": "kotlin", "ddl": ddl})
	if status != http.StatusOK || len(res["files"].([]any)) == 0 {
		t.Fatalf("generate: %d %v", status, res)
	}
	status, res = post(t, srv.URL+"/v1/preview", map[string]string{"database": "postgres", "ddl": ddl})
	if status != http.StatusOK || len(res["tables"].([]any)) != 1 {
		t.Fatalf("preview: %d %v", status, res)
	}
	status, res = post(t, srv.URL+"/v1/generate", map[string]string{"database": "oracle", "language": "rust", "ddl": ddl})
	if status != http.StatusBadRequest || !strings.Contains(res["error"].(string), "Oracle") {
		t.Errorf("rust+oracle: %d %v", status, res)
	}

	design := "erDiagram\n  USERS ||--o{ ORDERS : places\n  USERS {\n    int id PK\n  }\n  ORDERS {\n    int id PK\n  }"
	status, res = post(t, srv.URL+"/v1/generate", map[string]string{"database": "mysql", "language": "python", "design": design})
	if status != http.StatusOK || !strings.Contains(res["ddl"].(string), "AUTO_INCREMENT") || len(res["files"].([]any)) == 0 {
		t.Fatalf("generate from a design: %d %v", status, res)
	}
	status, res = post(t, srv.URL+"/v1/preview", map[string]string{"design": design})
	if status != http.StatusOK || res["format"] != "mermaid" || res["database"] != "postgres" ||
		!strings.Contains(res["ddl"].(string), "user_id integer NOT NULL") {
		t.Fatalf("preview of a design: %d %v", status, res)
	}

	resp, err := http.Post(srv.URL+"/mcp", "application/json",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"design_to_ddl","arguments":{"design":"Table a {\n id int [pk, increment]\n}","database":"sqlite"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), "integer PRIMARY KEY") {
		t.Errorf("mcp: %d %s", resp.StatusCode, b)
	}

	for _, path := range []string{"/", "/healthz", "/openapi.json"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s: %d", path, resp.StatusCode)
		}
	}

	resp, err = http.Post(srv.URL+"/v1/generate", "application/json", strings.NewReader(strings.Repeat("x", 300<<10)))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge && resp.StatusCode != http.StatusBadRequest {
		t.Errorf("huge body: %d", resp.StatusCode)
	}
}

func TestPaidRoute(t *testing.T) {
	srv := testServer(t, map[string]string{"X402_PAY_TO": "0x1111111111111111111111111111111111111111"}, true)

	if status, _ := post(t, srv.URL+"/v1/generate", map[string]string{"database": "sqlite", "language": "cpp", "ddl": ddl}); status != http.StatusPaymentRequired {
		t.Errorf("unpaid generate: %d", status)
	}
	if status, _ := post(t, srv.URL+"/v1/preview", map[string]string{"database": "sqlite", "ddl": ddl}); status != http.StatusOK {
		t.Errorf("preview: %d", status)
	}
}
