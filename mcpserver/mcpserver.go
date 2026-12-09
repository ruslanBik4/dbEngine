// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package mcpserver offers dbEngine to AI assistants as a Model Context
// Protocol (MCP) server: tools that turn a database design (DBML, Mermaid,
// Prisma, D2) into DDL, describe the tables of DDL, generate data-access code
// and read the schema of a live database.
//
// The package has no HTTP framework and no database drivers. Handle answers one
// JSON-RPC message, ServeStdio runs the stdio transport (cmd/dbengine-mcp) and
// ServeHTTP the Streamable HTTP transport with JSON answers; a fasthttp server
// such as the gozaurus gate calls Handle itself. A program that links database
// drivers gives Options.ReadSchema to offer read_schema and code from a live
// database.
package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/ruslanBik4/dbEngine/generators/codegenapi"
	"github.com/ruslanBik4/dbEngine/generators/schema"
)

// ProtocolVersions are the MCP revisions the server speaks, newest first.
var ProtocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// Options configure a Server.
type Options struct {
	Name    string // server name, "dbengine" by default
	Version string // server version, shown to clients

	// Limits of the DDL and designs; zero fields take codegenapi.DefaultLimits.
	Limits codegenapi.Limits

	// NoGenerate leaves out generate_code, for a public server that sells
	// generation elsewhere; GenerateNote then tells where.
	NoGenerate   bool
	GenerateNote string

	// Root enables writing results into files under this folder (dst_dir,
	// migrations_dir arguments). Empty: results are returned only.
	Root string

	// ReadSchema reads the schema of a live database (driver: postgres, mysql,
	// sqlite, oracle). Nil: no read_schema tool and no database_url argument.
	ReadSchema func(ctx context.Context, driver, url string) (*schema.Schema, error)

	// DefaultURL is the database_url used when a call gives none (DATABASE_URL).
	DefaultURL string
}

// Server answers MCP requests. It is safe for concurrent use.
type Server struct {
	opt   Options
	tools []tool
}

// New returns a server with the tools that opt allows.
func New(opt Options) *Server {
	if opt.Name == "" {
		opt.Name = "dbengine"
	}
	if opt.Version == "" {
		opt.Version = "dev"
	}
	s := &Server{opt: opt}
	s.tools = s.makeTools()

	return s
}

// JSON-RPC error codes.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Handle answers one JSON-RPC message. It returns nil for a notification or a
// response, which need no answer.
func (s *Server) Handle(ctx context.Context, msg []byte) []byte {
	var req rpcRequest
	if err := json.Unmarshal(msg, &req); err != nil {
		return marshal(rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"),
			Error: &rpcError{codeParse, "parse error: " + err.Error()}})
	}
	if req.Method == "" { // a response from the client, or garbage
		if len(req.ID) == 0 {
			return marshal(rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"),
				Error: &rpcError{codeInvalidRequest, "invalid request: no method"}})
		}
		return nil
	}
	notification := len(req.ID) == 0 || string(req.ID) == "null"

	result, rerr := s.dispatch(ctx, &req)
	if notification {
		return nil
	}
	res := rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result, Error: rerr}
	if rerr == nil && result == nil {
		res.Result = struct{}{}
	}

	return marshal(res)
}

func marshal(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		b, _ = json.Marshal(rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"),
			Error: &rpcError{codeInternal, err.Error()}})
	}
	return b
}

func (s *Server) dispatch(ctx context.Context, req *rpcRequest) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := ProtocolVersions[0]
		for _, v := range ProtocolVersions {
			if v == p.ProtocolVersion {
				version = v
			}
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo": map[string]any{"name": s.opt.Name, "title": "dbEngine", "version": s.opt.Version,
				"websiteUrl": codegenapi.Source},
			"instructions": s.instructions(),
		}, nil
	case "ping":
		return struct{}{}, nil
	case "tools/list":
		list := make([]map[string]any, 0, len(s.tools))
		for _, t := range s.tools {
			list = append(list, t.describe())
		}
		return map[string]any{"tools": list}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{codeInvalidParams, "invalid params: " + err.Error()}
		}
		for _, t := range s.tools {
			if t.name == p.Name {
				return s.call(ctx, t, p.Arguments), nil
			}
		}
		return nil, &rpcError{codeInvalidParams, "unknown tool " + p.Name}
	case "resources/list":
		return map[string]any{"resources": []any{}}, nil
	case "prompts/list":
		return map[string]any{"prompts": []any{}}, nil
	}
	if strings.HasPrefix(req.Method, "notifications/") {
		return nil, nil
	}

	return nil, &rpcError{codeMethodNotFound, "method not found: " + req.Method}
}

// call runs a tool; its errors are results with isError, so the model sees them.
func (s *Server) call(ctx context.Context, t tool, args json.RawMessage) map[string]any {
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage("{}")
	}
	text, structured, err := t.run(ctx, args)
	if err != nil {
		return map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": err.Error()}}}
	}
	res := map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}
	if structured != nil {
		res["structuredContent"] = structured
	}

	return res
}

func (s *Server) instructions() string {
	b := strings.Builder{}
	b.WriteString("dbEngine works database-first: the schema is the source of truth, not classes. ")
	b.WriteString("Start from a design (DBML, Mermaid erDiagram, Prisma, D2) with design_to_ddl, or from CREATE TABLE ")
	b.WriteString("statements; check what the generators read with preview")
	if s.opt.ReadSchema != nil {
		b.WriteString(", or read a live database with read_schema")
	}
	b.WriteString(". ")
	if s.opt.NoGenerate {
		b.WriteString(s.opt.GenerateNote)
	} else {
		b.WriteString("generate_code writes C# (Dapper), Rust (sqlx), Kotlin (Exposed), C++ (SOCI) or Python (DB-API) code ")
		b.WriteString("that uses each database's own types and SQL. Go code comes from cmd/generate_db.")
	}

	return b.String()
}

// ServeStdio reads newline-delimited JSON-RPC messages from r and writes the
// answers to w, until r ends or ctx is done. Requests run concurrently.
func (s *Server) ServeStdio(ctx context.Context, r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 32<<20)
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	write := func(b []byte) {
		mu.Lock()
		defer mu.Unlock()
		_, _ = w.Write(append(b, '\n'))
	}
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		msg := append([]byte(nil), line...)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if out := s.Handle(ctx, msg); out != nil {
				write(out)
			}
		}()
		if ctx.Err() != nil {
			break
		}
	}
	wg.Wait()
	if err := sc.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}

	return ctx.Err()
}

// MaxHTTPBody is the largest request ServeHTTP reads.
const MaxHTTPBody = 4 << 20

// ServeHTTP is the Streamable HTTP transport, answering every POST with
// application/json (no streams, no sessions): GET and DELETE answer 405.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "use POST with a JSON-RPC message", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxHTTPBody))
	if err != nil {
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	status, out := s.HandleHTTP(r.Context(), body)
	if out == nil {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(out)
}

// HandleHTTP answers the body of a Streamable HTTP POST: 202 and no body for
// notifications, 200 and the JSON-RPC answer otherwise.
func (s *Server) HandleHTTP(ctx context.Context, body []byte) (int, []byte) {
	out := s.Handle(ctx, body)
	if out == nil {
		return http.StatusAccepted, nil
	}

	return http.StatusOK, out
}

// errorf makes a tool error shown to the model.
func errorf(format string, args ...any) error { return fmt.Errorf(format, args...) }
